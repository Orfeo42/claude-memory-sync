package syncer

import (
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
	maxResponseBytes      = syncwire.MaxRequestSize
)

type apiClient struct {
	baseURL string
	token   string
	http    *http.Client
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
		baseURL: strings.TrimSuffix(cfg.ServerURL, "/"),
		token:   cfg.Token,
		http:    &http.Client{Transport: transport, Timeout: requestTimeout},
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

func (c *apiClient) extract(ctx context.Context, req syncwire.ExtractRequest) (syncwire.ExtractResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return syncwire.ExtractResponse{}, domain.Error(err, "encode extract request")
	}
	data, err := c.do(ctx, http.MethodPost, syncwire.PathExtracts, body)
	if err != nil {
		return syncwire.ExtractResponse{}, err
	}
	var resp syncwire.ExtractResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return syncwire.ExtractResponse{}, domain.Error(domain.ErrUpstream, "decode extract response", slog.String("cause", err.Error()))
	}
	return resp, nil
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

	switch resp.StatusCode {
	case http.StatusOK:
		return data, nil
	case http.StatusUnauthorized:
		return nil, domain.Error(domain.ErrUnauthorized, "memory server rejected the token", slog.String("api_path", path))
	case http.StatusConflict, http.StatusUnprocessableEntity:
		return nil, rejectionError(resp.StatusCode, data, path)
	case http.StatusRequestEntityTooLarge:
		return nil, domain.Error(domain.ErrValidation, "memory server refused the request as too large", slog.String("api_path", path), slog.Int("bytes", len(body)))
	default:
		return nil, domain.Error(domain.ErrUpstream, "unexpected memory server status", slog.String("api_path", path), slog.Int("status", resp.StatusCode))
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
