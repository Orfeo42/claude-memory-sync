package syncapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/syncwire"
)

const (
	bearerPrefix       = "Bearer "
	contentType        = "Content-Type"
	jsonContentType    = "application/json"
	contentTypeOptions = "X-Content-Type-Options"
	noSniff            = "nosniff"
)

type Authenticator interface {
	Authenticate(ctx context.Context, token string) (machines.Machine, error)
}

type Handler struct {
	auth      Authenticator
	reposRoot string
	converter machinestore.Converter
	extracts  ExtractStore
	cleaners  chan extractstore.Cleaner

	mu       sync.Mutex
	rendered []renderedCommit
}

type httpError struct {
	status    int
	rejection *syncwire.Rejection
}

func (e *httpError) Error() string {
	return http.StatusText(e.status)
}

func New(auth Authenticator, reposRoot string, converter machinestore.Converter, extracts ExtractStore, cleaners []extractstore.Cleaner) *Handler {
	idle := make(chan extractstore.Cleaner, len(cleaners))
	for _, cleaner := range cleaners {
		idle <- cleaner
	}

	return &Handler{auth: auth, reposRoot: reposRoot, converter: converter, extracts: extracts, cleaners: idle}
}

func reject(status int, code syncwire.Code, paths []string) error {
	rejection := syncwire.Rejection{Code: code, Paths: paths}.Normalize()
	return &httpError{status: status, rejection: &rejection}
}

func methodFor(path string) string {
	switch path {
	case syncwire.PathManifest:
		return http.MethodGet
	case syncwire.PathPush, syncwire.PathFiles, syncwire.PathExtracts, syncwire.PathExtractBatch:
		return http.MethodPost
	default:
		return ""
	}
}

func (h *Handler) authenticate(ctx context.Context, r *http.Request) (machines.Machine, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), bearerPrefix)
	if !ok || token == "" {
		return machines.Machine{}, &httpError{status: http.StatusUnauthorized}
	}

	machine, err := h.auth.Authenticate(ctx, token)
	if errors.Is(err, domain.ErrUnauthorized) {
		return machines.Machine{}, &httpError{status: http.StatusUnauthorized}
	}
	if err != nil {
		return machines.Machine{}, err
	}

	return machine, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	machine, err := h.authenticate(ctx, r)
	if err != nil {
		h.fail(ctx, w, err)
		return
	}

	method := methodFor(r.URL.Path)
	if method == "" {
		h.fail(ctx, w, &httpError{status: http.StatusNotFound}, slog.String("machine", machine.Name))
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		h.fail(ctx, w, &httpError{status: http.StatusMethodNotAllowed}, slog.String("machine", machine.Name))
		return
	}

	if r.URL.Path == syncwire.PathExtractBatch {
		h.storeExtractBatch(ctx, w, r, machine)
		return
	}

	var payload []byte
	switch r.URL.Path {
	case syncwire.PathPush:
		payload, err = h.push(ctx, w, r, machine)
	case syncwire.PathManifest:
		payload, err = h.manifest(ctx, machine)
	case syncwire.PathExtracts:
		payload, err = h.storeExtract(ctx, w, r, machine)
	default:
		payload, err = h.files(ctx, w, r, machine)
	}
	if err != nil {
		h.fail(ctx, w, err, slog.String("machine", machine.Name))
		return
	}

	writeBody(ctx, w, http.StatusOK, payload)
}

func (h *Handler) fail(ctx context.Context, w http.ResponseWriter, err error, attrs ...slog.Attr) {
	var httpErr *httpError
	if errors.As(err, &httpErr) {
		writeHTTPError(ctx, w, httpErr)
		return
	}

	status := domain.StatusCodeFromError(err)
	switch {
	case status == http.StatusBadGateway:
		domain.LogWarn(ctx, "sync request failed", err, attrs...)
	case status >= http.StatusInternalServerError:
		domain.LogError(ctx, "sync request failed", err, attrs...)
	}

	writeBody(ctx, w, status, staticBody(status))
}

func writeHTTPError(ctx context.Context, w http.ResponseWriter, err *httpError) {
	if err.rejection == nil {
		writeBody(ctx, w, err.status, staticBody(err.status))
		return
	}

	payload, marshalErr := json.Marshal(err.rejection)
	if marshalErr != nil {
		domain.LogError(ctx, "failed to encode rejection", marshalErr)
		writeBody(ctx, w, http.StatusInternalServerError, staticBody(http.StatusInternalServerError))
		return
	}

	writeBody(ctx, w, err.status, payload)
}

func staticBody(status int) []byte {
	return []byte(`{"error":"` + http.StatusText(status) + `"}`)
}

func writeBody(ctx context.Context, w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set(contentType, jsonContentType)
	w.Header().Set(contentTypeOptions, noSniff)
	w.WriteHeader(status)
	if _, err := io.Copy(w, bytes.NewReader(payload)); err != nil {
		domain.LogWarn(ctx, "failed to write response", err)
	}
}

func decodeError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &httpError{status: http.StatusRequestEntityTooLarge}
	}

	return &httpError{status: http.StatusBadRequest}
}

func validationRejection(err error) error {
	code := syncwire.CodeInvalidPath
	paths := []string{}
	for _, attr := range domain.ErrorAttrs(err) {
		switch attr.Key {
		case "code":
			code = syncwire.Code(attr.Value.String())
		case "path":
			if path := attr.Value.String(); path != "" {
				paths = []string{path}
			}
		}
	}

	return reject(http.StatusUnprocessableEntity, code, paths)
}
