package syncapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/syncwire"
)

const (
	batchBodyLimit    = 2 * syncwire.MaxExtractBatchSize
	ndjsonContentType = "application/x-ndjson"
)

type resultStream struct {
	encoder    *json.Encoder
	controller *http.ResponseController
	cancel     context.CancelFunc

	mu      sync.Mutex
	counts  map[syncwire.ExtractStatus]int
	dropped int
}

func (h *Handler) storeExtractBatch(ctx context.Context, w http.ResponseWriter, r *http.Request, machine machines.Machine) {
	spool, err := h.extracts.Spool()
	if err != nil {
		h.fail(ctx, w, err, slog.String("machine", machine.Name))
		return
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()

	parts, err := receiveExtractBatch(w, r, spool)
	if err != nil {
		h.fail(ctx, w, err, slog.String("machine", machine.Name))
		return
	}

	h.streamExtractResults(ctx, w, machine, spool, parts)
}

func receiveExtractBatch(w http.ResponseWriter, r *http.Request, spool *os.File) ([]syncwire.ExtractPart, error) {
	size, err := io.Copy(spool, http.MaxBytesReader(w, r.Body, batchBodyLimit))
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return nil, domain.Error(err, "write extract batch spool failed")
	}
	if err != nil {
		return nil, decodeError(err)
	}

	parts, err := syncwire.ExtractParts(spool, size)
	if errors.Is(err, domain.ErrValidation) {
		return nil, reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidExtract, nil)
	}
	if err != nil {
		return nil, domain.WrapError(err)
	}

	return parts, nil
}

func (h *Handler) streamExtractResults(ctx context.Context, w http.ResponseWriter, machine machines.Machine, spool io.ReaderAt, parts []syncwire.ExtractPart) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := &resultStream{
		encoder:    json.NewEncoder(w),
		controller: http.NewResponseController(w),
		cancel:     cancel,
		counts:     map[syncwire.ExtractStatus]int{},
	}
	w.Header().Set(contentType, ndjsonContentType)
	w.Header().Set(contentTypeOptions, noSniff)
	w.WriteHeader(http.StatusOK)
	if err := stream.controller.Flush(); err != nil {
		domain.LogWarn(ctx, "failed to write response", err)
		cancel()
	}

	queue := make(chan int, len(parts))
	for index := range parts {
		queue <- index
	}
	close(queue)

	var workers sync.WaitGroup
	for range cap(h.cleaners) {
		workers.Go(func() {
			for index := range queue {
				cleaner, ok := h.borrowCleaner(ctx)
				if !ok {
					return
				}
				result := func() syncwire.ExtractResult {
					defer func() { h.cleaners <- cleaner }()
					return h.storeExtractPart(context.WithoutCancel(ctx), machine, spool, parts[index], cleaner)
				}()
				result.Index = index
				stream.send(ctx, result)
			}
		})
	}
	workers.Wait()

	slog.InfoContext(ctx, "extract batch handled",
		slog.String("machine", machine.Name),
		slog.Int("parts", len(parts)),
		slog.Int(string(syncwire.ExtractStored), stream.counts[syncwire.ExtractStored]),
		slog.Int(string(syncwire.ExtractIgnored), stream.counts[syncwire.ExtractIgnored]),
		slog.Int(string(syncwire.ExtractMoved), stream.counts[syncwire.ExtractMoved]),
		slog.Int(string(syncwire.ExtractRejected), stream.counts[syncwire.ExtractRejected]),
		slog.Int(string(syncwire.ExtractFailed), stream.counts[syncwire.ExtractFailed]),
		slog.Int("dropped", stream.dropped))
}

func (h *Handler) storeExtractPart(ctx context.Context, machine machines.Machine, spool io.ReaderAt, part syncwire.ExtractPart, cleaner extractstore.Cleaner) syncwire.ExtractResult {
	header := part.Header
	key := extractstore.Key{Machine: machine.Name, Project: header.Project, Session: header.Session}
	upload := extractstore.Upload{
		Log:     header.Log,
		Tool:    header.Tool,
		Dropped: header.Dropped,
		From:    header.From,
		To:      header.To,
		Content: io.NewSectionReader(spool, part.Offset, header.Size),
	}
	if header.Size == 0 || header.Size > syncwire.MaxExtractSize || key.Validate() != nil || upload.Validate() != nil {
		return syncwire.ExtractResult{Status: syncwire.ExtractRejected}
	}

	var put extractstore.PutResult
	var err error
	func() {
		defer func() {
			if panicked := recover(); panicked != nil {
				err = domain.Error(domain.ErrInternal, "store extract panicked", slog.String("panic_type", fmt.Sprintf("%T", panicked)))
			}
		}()
		put, err = h.extracts.Put(ctx, key, upload, cleaner)
	}()
	if errors.Is(err, domain.ErrValidation) {
		return syncwire.ExtractResult{Status: syncwire.ExtractRejected}
	}
	if err != nil {
		domain.LogError(ctx, "store extract failed", err,
			slog.String("machine", machine.Name),
			slog.String("project", header.Project),
			slog.String("log", header.Log))
		return syncwire.ExtractResult{Status: syncwire.ExtractFailed}
	}

	result := syncwire.ExtractResult{Status: syncwire.ExtractIgnored, Entries: put.Entries, Dropped: put.Dropped}
	switch {
	case put.Moved:
		result.Status = syncwire.ExtractMoved
	case put.Stored:
		result.Status = syncwire.ExtractStored
	}
	return result
}

func (s *resultStream) send(ctx context.Context, result syncwire.ExtractResult) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.counts[result.Status]++
	s.dropped += result.Dropped
	if ctx.Err() != nil {
		return
	}

	err := s.encoder.Encode(result)
	if err == nil {
		err = s.controller.Flush()
	}
	if err != nil {
		domain.LogWarn(ctx, "failed to write response", err)
		s.cancel()
	}
}
