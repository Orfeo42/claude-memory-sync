package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/changes/httpapi"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/pipeline"
	pipelineapi "claude-memory-sync/internal/pipeline/httpapi"
)

const (
	writerToken = "writer-token"
	adminToken  = "admin-token"
	changeID    = "11111111-1111-1111-1111-111111111111"
	runID       = "22222222-2222-2222-2222-222222222222"
	sha         = "0123456789abcdef0123456789abcdef01234567"
)

var (
	changedPath = layout.Rule("a.md")
	createBody  = `{"run_id":"` + runID + `","flow":"dream","kind":"merged","reason":"duplicate","summary":"merged a and b","paths":["` + changedPath + `"],"commit_sha":"` + sha + `"}`
)

func newHandler(repo *changes.MockRepository) http.Handler {
	return pipelineapi.New(context.Background(), pipeline.NewService(&pipeline.MockRepository{}), writerToken, adminToken,
		httpapi.Register(changes.NewService(repo)))
}

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func echoCreate(_ context.Context, n changes.NewChange) (changes.Change, error) {
	return changes.Change{ID: changeID, RunID: n.RunID, Flow: n.Flow, Kind: n.Kind, Paths: n.Paths, CommitSHA: n.CommitSHA}, nil
}

func TestAuth(t *testing.T) {
	h := newHandler(&changes.MockRepository{
		ListChangesFunc: func(_ context.Context, _ changes.ListFilter) ([]changes.Change, error) { return nil, nil },
	})

	t.Run("no token is 401", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/changes", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("wrong token is 401", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/changes", "nope", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("writer token is accepted", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/changes", writerToken, "")
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("admin token is accepted on writer routes", func(t *testing.T) {
		rec := do(t, h, http.MethodGet, "/v1/changes", adminToken, "")
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("write route without token is 401", func(t *testing.T) {
		rec := do(t, h, http.MethodPost, "/v1/changes", "", createBody)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestCreateChange(t *testing.T) {
	t.Run("creates a change", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, createBody)
		require.Equal(t, http.StatusCreated, rec.Code)

		var got changes.Change
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, changeID, got.ID)
		assert.Equal(t, changes.NewChange{
			RunID:     runID,
			Flow:      "dream",
			Kind:      changes.KindMerged,
			Reason:    "duplicate",
			Summary:   "merged a and b",
			Paths:     []string{changedPath},
			CommitSHA: sha,
		}, repo.CreateChangeCalls()[0].N)
	})

	t.Run("rewritten kind is accepted", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}
		body := strings.Replace(createBody, `"merged"`, `"rewritten"`, 1)

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, changes.KindRewritten, repo.CreateChangeCalls()[0].N.Kind)
	})

	t.Run("topics kind is accepted", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}
		body := strings.Replace(createBody, `"merged"`, `"topics"`, 1)

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, changes.KindTopics, repo.CreateChangeCalls()[0].N.Kind)
	})

	t.Run("facts kind is accepted", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}
		body := strings.Replace(createBody, `"merged"`, `"facts"`, 1)

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, changes.KindFacts, repo.CreateChangeCalls()[0].N.Kind)
	})

	t.Run("learned kind is accepted", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}
		body := strings.Replace(createBody, `"merged"`, `"learned"`, 1)

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, body)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, changes.KindLearned, repo.CreateChangeCalls()[0].N.Kind)
	})

	t.Run("unknown kind is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, `"merged"`, `"deleted"`, 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("run id that is not a uuid is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, runID, "run-1", 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("short commit sha is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, sha, "abc123", 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("uppercase commit sha is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, sha, strings.ToUpper(sha), 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("sha256 commit is accepted", func(t *testing.T) {
		repo := &changes.MockRepository{CreateChangeFunc: echoCreate}
		body := strings.Replace(createBody, sha, strings.Repeat("ab", 32), 1)
		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusCreated, rec.Code)
	})

	t.Run("empty flow is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, `"flow":"dream"`, `"flow":""`, 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("empty summary is rejected", func(t *testing.T) {
		body := strings.Replace(createBody, `"summary":"merged a and b"`, `"summary":""`, 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("empty paths are rejected", func(t *testing.T) {
		body := strings.Replace(createBody, `["`+changedPath+`"]`, `[]`, 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("path traversal is 400", func(t *testing.T) {
		body := strings.Replace(createBody, changedPath, `../a.md`, 1)
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes", writerToken, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestListChanges(t *testing.T) {
	t.Run("returns a wrapped object and applies the default limit", func(t *testing.T) {
		repo := &changes.MockRepository{
			ListChangesFunc: func(_ context.Context, _ changes.ListFilter) ([]changes.Change, error) {
				return []changes.Change{{ID: changeID, Flow: "dream"}}, nil
			},
		}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/changes", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)

		var got struct {
			Changes []changes.Change `json:"changes"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		require.Len(t, got.Changes, 1)
		assert.Equal(t, []string{}, got.Changes[0].Paths)
		assert.Equal(t, 100, repo.ListChangesCalls()[0].F.Limit)
	})

	t.Run("passes filters", func(t *testing.T) {
		repo := &changes.MockRepository{
			ListChangesFunc: func(_ context.Context, _ changes.ListFilter) ([]changes.Change, error) { return nil, nil },
		}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/changes?run_id="+runID+"&flow=dream&undone=false&limit=5&before=2026-01-02T00:00:00Z", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"changes":[]`)

		f := repo.ListChangesCalls()[0].F
		require.NotNil(t, f.RunID)
		assert.Equal(t, runID, *f.RunID)
		require.NotNil(t, f.Flow)
		assert.Equal(t, "dream", *f.Flow)
		require.NotNil(t, f.Undone)
		assert.False(t, *f.Undone)
		assert.Equal(t, 5, f.Limit)
		require.NotNil(t, f.Before)
		assert.True(t, f.Before.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)))
	})

	t.Run("absent undone filter stays nil", func(t *testing.T) {
		repo := &changes.MockRepository{
			ListChangesFunc: func(_ context.Context, _ changes.ListFilter) ([]changes.Change, error) { return nil, nil },
		}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/changes", writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Nil(t, repo.ListChangesCalls()[0].F.Undone)
	})

	t.Run("limit over the maximum is rejected", func(t *testing.T) {
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodGet, "/v1/changes?limit=501", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("run id that is not a uuid is rejected", func(t *testing.T) {
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodGet, "/v1/changes?run_id=nope", writerToken, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

func TestGetChange(t *testing.T) {
	t.Run("returns the change", func(t *testing.T) {
		repo := &changes.MockRepository{
			GetChangeFunc: func(_ context.Context, id string) (changes.Change, error) {
				return changes.Change{ID: id, Flow: "dream", Paths: []string{changedPath}}, nil
			},
		}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/changes/"+changeID, writerToken, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, changeID, repo.GetChangeCalls()[0].ID)
		assert.Contains(t, rec.Body.String(), `"paths":["`+changedPath+`"]`)
	})

	t.Run("unknown id is 404", func(t *testing.T) {
		repo := &changes.MockRepository{
			GetChangeFunc: func(_ context.Context, _ string) (changes.Change, error) {
				return changes.Change{}, domain.Error(domain.ErrNotFound, "change not found")
			},
		}

		rec := do(t, newHandler(repo), http.MethodGet, "/v1/changes/"+changeID, writerToken, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestUndoneChange(t *testing.T) {
	undoBody := `{"undo_sha":"` + sha + `"}`

	t.Run("marks the change undone", func(t *testing.T) {
		repo := &changes.MockRepository{
			MarkUndoneFunc: func(_ context.Context, u changes.Undo) (changes.Change, error) {
				return changes.Change{ID: u.ID, UndoSHA: &u.UndoSHA}, nil
			},
		}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes/"+changeID+"/undone", writerToken, undoBody)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, changes.Undo{ID: changeID, UndoSHA: sha}, repo.MarkUndoneCalls()[0].U)
	})

	t.Run("malformed undo sha is rejected", func(t *testing.T) {
		rec := do(t, newHandler(&changes.MockRepository{}), http.MethodPost, "/v1/changes/"+changeID+"/undone", writerToken, `{"undo_sha":"xyz"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("already undone is 409", func(t *testing.T) {
		repo := &changes.MockRepository{
			MarkUndoneFunc: func(_ context.Context, _ changes.Undo) (changes.Change, error) {
				return changes.Change{}, domain.Error(domain.ErrConflict, "change already undone")
			},
		}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes/"+changeID+"/undone", writerToken, undoBody)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("unknown id is 404", func(t *testing.T) {
		repo := &changes.MockRepository{
			MarkUndoneFunc: func(_ context.Context, _ changes.Undo) (changes.Change, error) {
				return changes.Change{}, domain.Error(domain.ErrNotFound, "change not found")
			},
		}

		rec := do(t, newHandler(repo), http.MethodPost, "/v1/changes/"+changeID+"/undone", writerToken, undoBody)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
