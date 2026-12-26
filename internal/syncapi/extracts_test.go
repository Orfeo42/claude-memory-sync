package syncapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"claude-memory-sync/internal/api"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/syncapi"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/tooladapter/supported"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	extractProject = "HOME-alpha-project"
	extractSession = "00000000-0000-4000-8000-000000000001"
	extractContent = "fake extract line"
)

type keepCleaner struct{}

func (keepCleaner) CleanEntry(entry sessionextract.Entry) (sessionextract.Entry, bool) {
	return entry, true
}

type cancelOnRead struct {
	reader io.Reader
	cancel context.CancelFunc
}

func (c cancelOnRead) Read(p []byte) (int, error) {
	c.cancel()
	return c.reader.Read(p)
}

func newExtractEnv(t *testing.T, result extractstore.PutResult, putErr error) (*env, *syncapi.MockExtractStore, *bytes.Buffer) {
	t.Helper()

	received := &bytes.Buffer{}
	store := &syncapi.MockExtractStore{
		PutFunc: func(_ context.Context, _ extractstore.Key, upload extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			if _, err := io.Copy(received, upload.Content); err != nil {
				return extractstore.PutResult{}, err
			}
			return result, putErr
		},
	}
	e := newEnv(t)
	e.handler = api.New(syncapi.New(e.store, e.root, machinestore.New(supported.Registry()), store, []extractstore.Cleaner{keepCleaner{}}))

	return e, store, received
}

func extractRequest(content []byte) syncwire.ExtractRequest {
	return syncwire.ExtractRequest{Project: extractProject, Session: extractSession, Log: extractstore.MainLog, Content: content}
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	logs := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))

	return logs
}

func TestStoreExtract(t *testing.T) {
	t.Run("passes the token machine name and the request to the store", func(t *testing.T) {
		e, store, received := newExtractEnv(t, extractstore.PutResult{Stored: true, Entries: 3}, nil)

		req := extractRequest([]byte(extractContent))
		req.Dropped = 4

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, syncwire.ExtractResponse{Stored: true, Entries: 3}, decode[syncwire.ExtractResponse](t, rec))
		require.Len(t, store.PutCalls(), 1)
		call := store.PutCalls()[0]
		assert.Equal(t, extractstore.Key{Machine: alphaName, Project: extractProject, Session: extractSession}, call.Key)
		assert.Equal(t, extractstore.MainLog, call.Upload.Log)
		assert.Equal(t, 4, call.Upload.Dropped)
		assert.Equal(t, keepCleaner{}, call.Cleaner)
		assert.Equal(t, extractContent, received.String())
	})

	t.Run("passes the tool to the store", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{Stored: true}, nil)
		req := extractRequest([]byte(extractContent))
		req.Tool = "claude"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, store.PutCalls(), 1)
		assert.Equal(t, "claude", store.PutCalls()[0].Upload.Tool)
	})

	t.Run("accepts an empty tool", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{Stored: true}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent)))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, store.PutCalls(), 1)
		assert.Empty(t, store.PutCalls()[0].Upload.Tool)
	})

	t.Run("rejects an invalid tool", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		req := extractRequest([]byte(extractContent))
		req.Tool = "../escape"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, store.PutCalls())
	})

	t.Run("accepts a session id that is not a uuid", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{Stored: true}, nil)
		req := extractRequest([]byte(extractContent))
		req.Session = "ses_01HZX4-abc"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Len(t, store.PutCalls(), 1)
		assert.Equal(t, "ses_01HZX4-abc", store.PutCalls()[0].Key.Session)
	})

	t.Run("passes on a session that was not stored", func(t *testing.T) {
		e, _, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent)))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `{"stored":false,"entries":0,"dropped":0}`, rec.Body.String())
	})

	t.Run("logs the dropped count without any text", func(t *testing.T) {
		e, _, _ := newExtractEnv(t, extractstore.PutResult{Stored: true, Entries: 1, Dropped: 2}, nil)
		logs := captureLogs(t)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent)))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, logs.String(), `"dropped":2`)
		assert.Contains(t, logs.String(), `"machine":"alpha-pc"`)
		assert.NotContains(t, logs.String(), extractContent)
	})

	t.Run("accepts content of exactly the limit", func(t *testing.T) {
		e, _, received := newExtractEnv(t, extractstore.PutResult{Stored: true}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest(bytes.Repeat([]byte("a"), syncwire.MaxExtractSize)))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, syncwire.MaxExtractSize, received.Len())
	})

	t.Run("returns the cleaner after a panic of the store", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		store.PutFunc = func(context.Context, extractstore.Key, extractstore.Upload, extractstore.Cleaner) (extractstore.PutResult, error) {
			panic("fake store panic")
		}
		assert.Panics(t, func() { e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent))) })
		store.PutFunc = func(context.Context, extractstore.Key, extractstore.Upload, extractstore.Cleaner) (extractstore.PutResult, error) {
			return extractstore.PutResult{Stored: true}, nil
		}
		ctx, cancel := context.WithTimeout(t.Context(), batchTimeout)
		defer cancel()
		body, err := json.Marshal(extractRequest([]byte(extractContent)))
		require.NoError(t, err)
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, syncwire.PathExtracts, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+e.alphaTok)
		rec := httptest.NewRecorder()

		e.handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("stops waiting for a cleaner when the request is cancelled", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		store.PutFunc = func(context.Context, extractstore.Key, extractstore.Upload, extractstore.Cleaner) (extractstore.PutResult, error) {
			close(started)
			<-release
			return extractstore.PutResult{Stored: true}, nil
		}
		body, err := json.Marshal(extractRequest([]byte(extractContent)))
		require.NoError(t, err)
		done := make(chan int)
		go func() { done <- e.do(http.MethodPost, syncwire.PathExtracts, e.alphaTok, body).Code }()
		<-started
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, syncwire.PathExtracts, cancelOnRead{reader: bytes.NewReader(body), cancel: cancel})
		req.Header.Set("Authorization", "Bearer "+e.alphaTok)
		rec := httptest.NewRecorder()

		e.handler.ServeHTTP(rec, req)
		close(release)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Equal(t, http.StatusOK, <-done)
		assert.Len(t, store.PutCalls(), 1)
	})

	t.Run("rejects a request without a token", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.post(syncwire.PathExtracts, "", extractRequest([]byte(extractContent)))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects GET", func(t *testing.T) {
		e, _, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.do(http.MethodGet, syncwire.PathExtracts, e.alphaTok, nil)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		assert.Equal(t, http.MethodPost, rec.Header().Get("Allow"))
	})

	t.Run("rejects an unknown field", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.do(http.MethodPost, syncwire.PathExtracts, e.alphaTok, []byte(`{"machine":"beta-laptop"}`))

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects empty content", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest(nil))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects content over the limit", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest(bytes.Repeat([]byte("a"), syncwire.MaxExtractSize+1)))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects a body over the limit", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest(bytes.Repeat([]byte("a"), syncwire.MaxExtractSize+64<<10)))

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects an invalid project", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		req := extractRequest([]byte(extractContent))
		req.Project = "../escape"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects an invalid session", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		req := extractRequest([]byte(extractContent))
		req.Session = "../escape"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects an invalid log", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		req := extractRequest([]byte(extractContent))
		req.Log = "../escape"

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("rejects a negative dropped count", func(t *testing.T) {
		e, store, _ := newExtractEnv(t, extractstore.PutResult{}, nil)
		req := extractRequest([]byte(extractContent))
		req.Dropped = -1

		rec := e.post(syncwire.PathExtracts, e.alphaTok, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, store.PutCalls())
	})

	t.Run("maps a store validation error to invalid_extract", func(t *testing.T) {
		e, _, _ := newExtractEnv(t, extractstore.PutResult{}, domain.Error(domain.ErrValidation, "fake invalid extract"))

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent)))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
	})

	t.Run("answers a store failure with a static body and logs no content", func(t *testing.T) {
		e, _, _ := newExtractEnv(t, extractstore.PutResult{}, domain.Error(domain.ErrInternal, "fake store failure"))
		logs := captureLogs(t)

		rec := e.post(syncwire.PathExtracts, e.alphaTok, extractRequest([]byte(extractContent)))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"Internal Server Error"}`, rec.Body.String())
		assert.Contains(t, logs.String(), "sync request failed")
		assert.NotContains(t, logs.String(), extractContent)
	})
}
