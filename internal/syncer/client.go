package syncer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/syncwire"
)

const (
	apiName               = "memory-server"
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 2 * time.Minute
	requestTimeout        = 5 * time.Minute
	answerIdleTimeout     = 5 * time.Minute
	maxResponseBytes      = syncwire.MaxRequestSize
)

type apiClient struct {
	baseURL    string
	token      string
	http       *http.Client
	stream     *http.Client
	answerIdle time.Duration
	batchLimit int
	batchParts int
}

type extractPart struct {
	header   syncwire.ExtractHeader
	content  []byte
	wireSize int
}

type extractAnswers struct {
	body      io.ReadCloser
	lines     *bufio.Scanner
	cancel    context.CancelFunc
	idle      *time.Timer
	idleLimit time.Duration
	sent      int
	received  int
	result    syncwire.ExtractResult
	failure   error
}

type missingContentError struct {
	paths []string
}

func (e *missingContentError) Error() string {
	return "memory server lacks file content"
}

func newAPIClient(cfg Config) *apiClient {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}
	return &apiClient{
		baseURL:    strings.TrimSuffix(cfg.ServerURL, "/"),
		token:      cfg.Token,
		http:       &http.Client{Transport: transport, Timeout: requestTimeout},
		stream:     &http.Client{Transport: transport},
		answerIdle: answerIdleTimeout,
		batchLimit: syncwire.MaxExtractBatchSize,
		batchParts: syncwire.MaxExtractBatchParts,
	}
}

func (c *apiClient) push(ctx context.Context, req syncwire.PushRequest) (syncwire.PushResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return syncwire.PushResponse{}, domain.Error(err, "encode push request")
	}
	data, err := c.do(ctx, http.MethodPost, syncwire.PathPush, body)
	if err != nil {
		return syncwire.PushResponse{}, err
	}
	var resp syncwire.PushResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return syncwire.PushResponse{}, domain.Error(domain.ErrUpstream, "decode push response", slog.String("cause", err.Error()))
	}
	return resp, nil
}

func (c *apiClient) extractBatch(ctx context.Context, parts []extractPart) (*extractAnswers, error) {
	path := syncwire.PathExtractBatch
	ctx, cancel := context.WithCancelCause(ctx)
	answers := &extractAnswers{
		body:      http.NoBody,
		cancel:    func() { cancel(nil) },
		idle:      time.AfterFunc(c.answerIdle, func() { cancel(context.DeadlineExceeded) }),
		idleLimit: c.answerIdle,
		sent:      len(parts),
	}
	open := false
	defer func() {
		if !open {
			answers.close()
		}
	}()
	body, writer := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, body)
	if err != nil {
		return nil, domain.Error(err, "build request", slog.String("api_path", path))
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/octet-stream")

	size := 0
	for _, part := range parts {
		size += len(part.content)
	}
	go func() {
		for _, part := range parts {
			if err := syncwire.WriteExtract(writer, part.header, part.content); err != nil {
				_ = writer.CloseWithError(err)
				return
			}
		}
		_ = writer.Close()
	}()

	resp, err := c.stream.Do(req)
	if err != nil {
		return nil, domain.Error(&domain.UpstreamUnreachableError{API: apiName, Cause: err}, "send request", slog.String("api_path", path))
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		if err != nil {
			return nil, domain.Error(&domain.UpstreamUnreachableError{API: apiName, Cause: err}, "read response", slog.String("api_path", path))
		}
		return nil, statusError(resp.StatusCode, data, path, size)
	}

	open = true
	answers.body, answers.lines = resp.Body, bufio.NewScanner(resp.Body)
	return answers, nil
}

func (a *extractAnswers) next() bool {
	path := syncwire.PathExtractBatch
	if !a.lines.Scan() {
		if err := a.lines.Err(); err != nil {
			a.failure = domain.Error(&domain.UpstreamUnreachableError{API: apiName, Cause: err}, "read response", slog.String("api_path", path))
		}
		return false
	}
	a.idle.Reset(a.idleLimit)
	var result syncwire.ExtractResult
	if err := json.Unmarshal(a.lines.Bytes(), &result); err != nil {
		a.failure = domain.Error(domain.ErrUpstream, "decode extract result", slog.String("cause", err.Error()))
		return false
	}
	if a.received == a.sent {
		a.failure = domain.Error(domain.ErrUpstream, "memory server answered more logs than were sent", slog.String("api_path", path))
		return false
	}
	a.received++
	a.result = result
	return true
}

func (a *extractAnswers) close() {
	a.idle.Stop()
	_ = a.body.Close()
	a.cancel()
}

func (c *apiClient) manifest(ctx context.Context) (syncwire.ManifestResponse, error) {
	data, err := c.do(ctx, http.MethodGet, syncwire.PathManifest, nil)
	if err != nil {
		return syncwire.ManifestResponse{}, err
	}
	var resp syncwire.ManifestResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return syncwire.ManifestResponse{}, domain.Error(domain.ErrUpstream, "decode manifest response", slog.String("cause", err.Error()))
	}
	return resp.Normalize(), nil
}

func (c *apiClient) files(ctx context.Context, req syncwire.FilesRequest) (syncwire.FilesResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return syncwire.FilesResponse{}, domain.Error(err, "encode files request")
	}
	data, err := c.do(ctx, http.MethodPost, syncwire.PathFiles, body)
	if err != nil {
		return syncwire.FilesResponse{}, err
	}
	var resp syncwire.FilesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return syncwire.FilesResponse{}, domain.Error(domain.ErrUpstream, "decode files response", slog.String("cause", err.Error()))
	}
	return resp.Normalize(), nil
}

func (c *apiClient) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, domain.Error(err, "build request", slog.String("api_path", path))
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, domain.Error(&domain.UpstreamUnreachableError{API: apiName, Cause: err}, "send request", slog.String("api_path", path))
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, domain.Error(&domain.UpstreamUnreachableError{API: apiName, Cause: err}, "read response", slog.String("api_path", path))
	}

	if resp.StatusCode == http.StatusOK {
		return data, nil
	}
	return nil, statusError(resp.StatusCode, data, path, len(body))
}

func statusError(status int, data []byte, path string, sent int) error {
	switch status {
	case http.StatusUnauthorized:
		return domain.Error(domain.ErrUnauthorized, "memory server rejected the token", slog.String("api_path", path))
	case http.StatusConflict, http.StatusUnprocessableEntity:
		return rejectionError(status, data, path)
	case http.StatusRequestEntityTooLarge:
		return domain.Error(domain.ErrValidation, "memory server refused the request as too large", slog.String("api_path", path), slog.Int("bytes", sent))
	default:
		return domain.Error(domain.ErrUpstream, "unexpected memory server status", slog.String("api_path", path), slog.Int("status", status))
	}
}

func rejectionError(status int, data []byte, path string) error {
	var rejection syncwire.Rejection
	if err := json.Unmarshal(data, &rejection); err != nil {
		return domain.Error(domain.ErrUpstream, "decode rejection", slog.String("api_path", path), slog.Int("status", status), slog.String("cause", err.Error()))
	}
	rejection = rejection.Normalize()
	if status == http.StatusConflict && rejection.Code == syncwire.CodeMissingContent {
		return &missingContentError{paths: rejection.Paths}
	}
	return domain.Error(domain.ErrValidation, "memory server rejected the request",
		slog.String("api_path", path),
		slog.Int("status", status),
		slog.String("code", string(rejection.Code)),
		slog.String("paths", strings.Join(rejection.Paths, ",")),
	)
}
