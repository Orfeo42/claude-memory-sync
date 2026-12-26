package syncapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-memory-sync/internal/api"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/syncapi"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/tooladapter/supported"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	batchTimeout = 10 * time.Second
	secondLog    = "agent-second"
)

type putFunc = func(context.Context, extractstore.Key, extractstore.Upload, extractstore.Cleaner) (extractstore.PutResult, error)

type namedCleaner struct {
	keepCleaner

	name string
}

type brokenWriter struct {
	*httptest.ResponseRecorder
}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errors.New("fake broken connection")
}

type batchEnv struct {
	*env

	extracts *syncapi.MockExtractStore
	spool    string
}

func newBatchEnv(t *testing.T, put putFunc, cleaners ...extractstore.Cleaner) batchEnv {
	t.Helper()

	spool := t.TempDir()
	store := &syncapi.MockExtractStore{
		PutFunc: put,
		SpoolFunc: func() (*os.File, error) {
			return os.CreateTemp(spool, "spool-*")
		},
	}
	if len(cleaners) == 0 {
		cleaners = []extractstore.Cleaner{keepCleaner{}}
	}
	e := newEnv(t)
	e.handler = api.New(syncapi.New(e.store, e.root, machinestore.New(supported.Registry()), store, cleaners))

	return batchEnv{env: e, extracts: store, spool: spool}
}

func answer(result extractstore.PutResult, err error) putFunc {
	return func(context.Context, extractstore.Key, extractstore.Upload, extractstore.Cleaner) (extractstore.PutResult, error) {
		return result, err
	}
}

func batchHeader(log string) syncwire.ExtractHeader {
	return syncwire.ExtractHeader{Project: extractProject, Session: extractSession, Log: log}
}

func batchPart(t *testing.T, header syncwire.ExtractHeader, content string) []byte {
	t.Helper()

	out := &bytes.Buffer{}
	require.NoError(t, syncwire.WriteExtract(out, header, []byte(content)))

	return out.Bytes()
}

func twoParts(t *testing.T) []byte {
	t.Helper()

	return append(batchPart(t, batchHeader(extractstore.MainLog), extractContent), batchPart(t, batchHeader(secondLog), extractContent)...)
}

func results(t *testing.T, rec *httptest.ResponseRecorder) []syncwire.ExtractResult {
	t.Helper()

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	out := []syncwire.ExtractResult{}
	decoder := json.NewDecoder(rec.Body)
	for decoder.More() {
		var result syncwire.ExtractResult
		require.NoError(t, decoder.Decode(&result))
		out = append(out, result)
	}

	return out
}

func (e batchEnv) send(body []byte) *httptest.ResponseRecorder {
	return e.do(http.MethodPost, syncwire.PathExtractBatch, e.alphaTok, body)
}

func (e batchEnv) assertNoSpool(t *testing.T) {
	t.Helper()

	entries, err := os.ReadDir(e.spool)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func nextResult(t *testing.T, lines *bufio.Reader) syncwire.ExtractResult {
	t.Helper()

	line, err := lines.ReadBytes('\n')
	require.NoError(t, err)
	var result syncwire.ExtractResult
	require.NoError(t, json.Unmarshal(line, &result))

	return result
}

func TestStoreExtractBatch(t *testing.T) {
	t.Run("streams each result before the next part is finished", func(t *testing.T) {
		release := make(chan struct{})
		e := newBatchEnv(t, func(_ context.Context, _ extractstore.Key, upload extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			if upload.Log == secondLog {
				<-release
			}
			return extractstore.PutResult{Stored: true}, nil
		})
		server := httptest.NewServer(e.handler)
		t.Cleanup(server.Close)
		ctx, cancel := context.WithTimeout(t.Context(), batchTimeout)
		t.Cleanup(cancel)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+syncwire.PathExtractBatch, bytes.NewReader(twoParts(t)))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+e.alphaTok)

		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		lines := bufio.NewReader(resp.Body)
		first := nextResult(t, lines)
		close(release)
		second := nextResult(t, lines)

		assert.Equal(t, "application/x-ndjson", resp.Header.Get("Content-Type"))
		assert.Equal(t, syncwire.ExtractResult{Index: 0, Status: syncwire.ExtractStored}, first)
		assert.Equal(t, syncwire.ExtractResult{Index: 1, Status: syncwire.ExtractStored}, second)
		_, err = lines.ReadByte()
		assert.ErrorIs(t, err, io.EOF)
	})

	t.Run("passes the header, the content and the token machine to the store", func(t *testing.T) {
		received := &bytes.Buffer{}
		e := newBatchEnv(t, func(_ context.Context, _ extractstore.Key, upload extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			_, err := io.Copy(received, upload.Content)
			return extractstore.PutResult{Stored: true}, err
		})
		header := batchHeader(extractstore.MainLog)
		header.Tool, header.Dropped, header.From, header.To = "claude", 4, 10, 20

		e.send(batchPart(t, header, extractContent))

		require.Len(t, e.extracts.PutCalls(), 1)
		call := e.extracts.PutCalls()[0]
		assert.Equal(t, extractstore.Key{Machine: alphaName, Project: extractProject, Session: extractSession}, call.Key)
		assert.Equal(t, "claude", call.Upload.Tool)
		assert.Equal(t, 4, call.Upload.Dropped)
		assert.Equal(t, int64(10), call.Upload.From)
		assert.Equal(t, int64(20), call.Upload.To)
		assert.Equal(t, extractContent, received.String())
	})

	t.Run("answers stored with the counts", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true, Entries: 3, Dropped: 2}, nil))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractStored, Entries: 3, Dropped: 2}}, got)
	})

	t.Run("answers moved", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Moved: true}, nil))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractMoved}}, got)
	})

	t.Run("answers ignored", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractIgnored}}, got)
	})

	t.Run("rejects a part without content", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), "")))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractRejected}}, got)
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("rejects a part over the size limit", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), strings.Repeat("a", syncwire.MaxExtractSize+1))))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractRejected}}, got)
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("rejects a part with an invalid key", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))
		header := batchHeader(extractstore.MainLog)
		header.Project = "../escape"

		got := results(t, e.send(batchPart(t, header, extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractRejected}}, got)
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("rejects a part with an invalid upload", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))

		got := results(t, e.send(batchPart(t, batchHeader("../escape"), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractRejected}}, got)
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("rejects a part the store finds invalid", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, domain.Error(domain.ErrValidation, "fake invalid extract")))

		got := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractRejected}}, got)
	})

	t.Run("answers failed, logs it and goes on with the other parts", func(t *testing.T) {
		e := newBatchEnv(t, func(_ context.Context, _ extractstore.Key, upload extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			if upload.Log == extractstore.MainLog {
				return extractstore.PutResult{}, domain.Error(domain.ErrInternal, "fake store failure")
			}
			return extractstore.PutResult{Stored: true, Dropped: 2}, nil
		})
		logs := captureLogs(t)

		got := results(t, e.send(twoParts(t)))

		assert.Equal(t, []syncwire.ExtractResult{
			{Index: 0, Status: syncwire.ExtractFailed},
			{Index: 1, Status: syncwire.ExtractStored, Dropped: 2},
		}, got)
		assert.Contains(t, logs.String(), `"msg":"store extract failed"`)
		assert.Contains(t, logs.String(), `"project":"`+extractProject+`"`)
		assert.Contains(t, logs.String(), `"log":"main"`)
		assert.Contains(t, logs.String(), `"parts":2,"stored":1,"ignored":0,"moved":0,"rejected":0,"failed":1,"dropped":2`)
		assert.Contains(t, logs.String(), `"machine":"alpha-pc"`)
		assert.NotContains(t, logs.String(), extractContent)
		e.assertNoSpool(t)
	})

	t.Run("answers failed for a part that panics and keeps the cleaner", func(t *testing.T) {
		e := newBatchEnv(t, func(_ context.Context, _ extractstore.Key, upload extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			if upload.Log == secondLog {
				panic("fake session text")
			}
			return extractstore.PutResult{Stored: true}, nil
		})
		logs := captureLogs(t)
		body := append(twoParts(t), batchPart(t, batchHeader("agent-third"), extractContent)...)

		got := results(t, e.send(body))

		assert.Equal(t, []syncwire.ExtractResult{
			{Index: 0, Status: syncwire.ExtractStored},
			{Index: 1, Status: syncwire.ExtractFailed},
			{Index: 2, Status: syncwire.ExtractStored},
		}, got)
		assert.Contains(t, logs.String(), `"level":"ERROR","msg":"store extract failed"`)
		assert.Contains(t, logs.String(), `store extract panicked`)
		assert.Contains(t, logs.String(), `"machine":"alpha-pc"`)
		assert.Contains(t, logs.String(), `"project":"`+extractProject+`"`)
		assert.Contains(t, logs.String(), `"log":"`+secondLog+`"`)
		assert.Contains(t, logs.String(), `"panic_type":"string"`)
		assert.NotContains(t, logs.String(), "fake session text")
		e.assertNoSpool(t)

		following := results(t, e.send(batchPart(t, batchHeader(extractstore.MainLog), extractContent)))

		assert.Equal(t, []syncwire.ExtractResult{{Status: syncwire.ExtractStored}}, following)
	})

	t.Run("stores parts at the same time with one cleaner each", func(t *testing.T) {
		started := make(chan extractstore.Cleaner, 2)
		release := make(chan struct{})
		e := newBatchEnv(t, func(_ context.Context, _ extractstore.Key, _ extractstore.Upload, cleaner extractstore.Cleaner) (extractstore.PutResult, error) {
			started <- cleaner
			<-release
			return extractstore.PutResult{Stored: true}, nil
		}, namedCleaner{name: "first"}, namedCleaner{name: "second"})
		body := twoParts(t)
		done := make(chan *httptest.ResponseRecorder)

		go func() { done <- e.send(body) }()
		used := []extractstore.Cleaner{<-started, <-started}
		close(release)

		assert.Len(t, results(t, <-done), 2)
		assert.ElementsMatch(t, []extractstore.Cleaner{namedCleaner{name: "first"}, namedCleaner{name: "second"}}, used)
	})

	t.Run("accepts an empty body", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))

		rec := e.send(nil)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
		assert.Empty(t, rec.Body.String())
		assert.Empty(t, e.extracts.PutCalls())
		e.assertNoSpool(t)
	})

	t.Run("rejects a body over the limit", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))

		rec := e.send(make([]byte, 2*syncwire.MaxExtractBatchSize+1))

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.Empty(t, e.extracts.PutCalls())
		e.assertNoSpool(t)
	})

	t.Run("stores nothing when the framing is invalid", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))
		body := append(batchPart(t, batchHeader(extractstore.MainLog), extractContent), []byte("not json\n")...)

		rec := e.send(body)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, e.extracts.PutCalls())
		e.assertNoSpool(t)
	})

	t.Run("stores nothing of a batch with too many parts", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))
		part := batchPart(t, batchHeader(extractstore.MainLog), extractContent)

		rec := e.send(bytes.Repeat(part, syncwire.MaxExtractBatchParts+1))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"code":"invalid_extract","paths":[]}`, rec.Body.String())
		assert.Empty(t, e.extracts.PutCalls())
		e.assertNoSpool(t)
	})

	t.Run("answers a spool failure with a static body", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))
		e.extracts.SpoolFunc = func() (*os.File, error) {
			return nil, domain.Error(domain.ErrInternal, "fake spool failure")
		}

		rec := e.send(twoParts(t))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"Internal Server Error"}`, rec.Body.String())
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("answers a failed spool write as an internal error", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))
		e.extracts.SpoolFunc = func() (*os.File, error) {
			return os.Open(os.DevNull)
		}

		rec := e.send(twoParts(t))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("starts no further part after the request is cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var putCtxErr atomic.Value
		e := newBatchEnv(t, func(putCtx context.Context, _ extractstore.Key, _ extractstore.Upload, _ extractstore.Cleaner) (extractstore.PutResult, error) {
			cancel()
			if err := putCtx.Err(); err != nil {
				putCtxErr.Store(err)
			}
			return extractstore.PutResult{Stored: true}, nil
		})
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, syncwire.PathExtractBatch, bytes.NewReader(twoParts(t)))
		req.Header.Set("Authorization", "Bearer "+e.alphaTok)
		rec := httptest.NewRecorder()

		e.handler.ServeHTTP(rec, req)

		assert.Len(t, e.extracts.PutCalls(), 1)
		assert.Nil(t, putCtxErr.Load())
		assert.Empty(t, rec.Body.String())
		e.assertNoSpool(t)
	})

	t.Run("starts no further part after a write fails", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{Stored: true}, nil))
		req := httptest.NewRequest(http.MethodPost, syncwire.PathExtractBatch, bytes.NewReader(twoParts(t)))
		req.Header.Set("Authorization", "Bearer "+e.alphaTok)

		e.handler.ServeHTTP(brokenWriter{httptest.NewRecorder()}, req)

		assert.Len(t, e.extracts.PutCalls(), 1)
		e.assertNoSpool(t)
	})

	t.Run("rejects a request without a token", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))

		rec := e.do(http.MethodPost, syncwire.PathExtractBatch, "", twoParts(t))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, e.extracts.SpoolCalls())
		assert.Empty(t, e.extracts.PutCalls())
	})

	t.Run("rejects GET", func(t *testing.T) {
		e := newBatchEnv(t, answer(extractstore.PutResult{}, nil))

		rec := e.do(http.MethodGet, syncwire.PathExtractBatch, e.alphaTok, nil)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		assert.Equal(t, http.MethodPost, rec.Header().Get("Allow"))
	})
}
