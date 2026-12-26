package syncapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/syncwire"
)

const extractFieldsOverhead = 4 << 10

//go:generate go tool moq -out extracts_mock.go . ExtractStore:MockExtractStore

type ExtractStore interface {
	Spool() (*os.File, error)
	Put(ctx context.Context, key extractstore.Key, upload extractstore.Upload, cleaner extractstore.Cleaner) (extractstore.PutResult, error)
}

func (h *Handler) storeExtract(ctx context.Context, w http.ResponseWriter, r *http.Request, machine machines.Machine) ([]byte, error) {
	limit := base64.StdEncoding.EncodedLen(syncwire.MaxExtractSize) + extractFieldsOverhead
	r.Body = http.MaxBytesReader(w, r.Body, int64(limit))
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req syncwire.ExtractRequest
	if err := decoder.Decode(&req); err != nil {
		return nil, decodeError(err)
	}

	key := extractstore.Key{Machine: machine.Name, Project: req.Project, Session: req.Session}
	upload := extractstore.Upload{Log: req.Log, Tool: req.Tool, Dropped: req.Dropped, Content: bytes.NewReader(req.Content)}
	if len(req.Content) == 0 || len(req.Content) > syncwire.MaxExtractSize || key.Validate() != nil || upload.Validate() != nil {
		return nil, reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidExtract, nil)
	}

	cleaner, ok := h.borrowCleaner(ctx)
	if !ok {
		return nil, &httpError{status: http.StatusServiceUnavailable}
	}
	defer func() { h.cleaners <- cleaner }()

	result, err := h.extracts.Put(ctx, key, upload, cleaner)
	if errors.Is(err, domain.ErrValidation) {
		return nil, reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidExtract, nil)
	}
	if err != nil {
		return nil, err
	}

	if result.Dropped > 0 {
		slog.InfoContext(ctx, "extract entries dropped",
			slog.String("machine", machine.Name),
			slog.String("project", req.Project),
			slog.String("log", req.Log),
			slog.Int("dropped", result.Dropped))
	}

	return json.Marshal(syncwire.ExtractResponse{Stored: result.Stored, Entries: result.Entries, Dropped: result.Dropped})
}

func (h *Handler) borrowCleaner(ctx context.Context) (extractstore.Cleaner, bool) {
	select {
	case <-ctx.Done():
		return nil, false
	case cleaner := <-h.cleaners:
		if ctx.Err() != nil {
			h.cleaners <- cleaner
			return nil, false
		}
		return cleaner, true
	}
}
