package syncapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/api"
	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/intake"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/syncapi"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/tooladapter/supported"
	"claude-memory-sync/internal/usage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	alphaName = "alpha-pc"
	betaName  = "beta-laptop"

	rightToLeftOverride = 0x202e
)

type env struct {
	t         *testing.T
	root      string
	store     machines.Store
	handler   http.Handler
	alphaTok  string
	betaTok   string
	alphaDir  string
	canonical string
}

func newEnv(t *testing.T) *env {
	t.Helper()

	root := t.TempDir()
	reposRoot := filepath.Join(root, "repos")
	require.NoError(t, gitserver.EnsureCanonical(t.Context(), reposRoot))

	store := machines.Store{Path: filepath.Join(root, "state", "machines.json")}
	alpha, err := store.Issue(t.Context(), alphaName, time.Now())
	require.NoError(t, err)
	beta, err := store.Issue(t.Context(), betaName, time.Now())
	require.NoError(t, err)

	return &env{
		t:         t,
		root:      reposRoot,
		store:     store,
		handler:   api.New(syncapi.New(store, reposRoot, machinestore.New(supported.Registry()), nil, nil)),
		alphaTok:  alpha.Token,
		betaTok:   beta.Token,
		alphaDir:  gitserver.ClientDir(reposRoot, alphaName),
		canonical: gitserver.CanonicalDir(reposRoot),
	}
}

func (e *env) do(method, path, token string, body []byte) *httptest.ResponseRecorder {
	e.t.Helper()

	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)

	return rec
}

func (e *env) post(path, token string, payload any) *httptest.ResponseRecorder {
	e.t.Helper()

	body, err := json.Marshal(payload)
	require.NoError(e.t, err)

	return e.do(http.MethodPost, path, token, body)
}

func (e *env) push(token string, req syncwire.PushRequest) *httptest.ResponseRecorder {
	e.t.Helper()

	return e.post(syncwire.PathPush, token, req)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var out T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	return out
}

func validLists(t *testing.T) string {
	t.Helper()

	data, err := synclist.DefaultClient().Marshal()
	require.NoError(t, err)

	return string(data)
}

func withContent(path, content string) syncwire.File {
	data := []byte(content)
	return syncwire.File{Path: path, SHA256: syncwire.Sum(data), Content: &data}
}

func manifestEntry(path, content string) syncwire.Entry {
	return syncwire.Entry{Path: path, SHA256: syncwire.Sum([]byte(content)), Size: int64(len(content))}
}

func omitted(path, content string) syncwire.File {
	return syncwire.File{Path: path, SHA256: syncwire.Sum([]byte(content))}
}

func (e *env) git(dir string, args ...string) string {
	e.t.Helper()

	return strings.TrimSpace(gittest.RunGit(e.t, "", nil, append([]string{"-C", dir}, args...)...))
}

func (e *env) treePaths(dir string) []string {
	e.t.Helper()

	return strings.Fields(e.git(dir, "ls-tree", "-r", "--name-only", "refs/heads/main"))
}

func (e *env) commitCount(dir string) string {
	e.t.Helper()

	return e.git(dir, "rev-list", "--count", "refs/heads/main")
}

func TestAuthentication(t *testing.T) {
	t.Run("rejects a request without a token", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodGet, syncwire.PathManifest, "", nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.JSONEq(t, `{"error":"Unauthorized"}`, rec.Body.String())
	})

	t.Run("rejects a wrong token on every endpoint", func(t *testing.T) {
		e := newEnv(t)

		assert.Equal(t, http.StatusUnauthorized, e.do(http.MethodGet, syncwire.PathManifest, "wrong", nil).Code)
		assert.Equal(t, http.StatusUnauthorized, e.push("wrong", syncwire.PushRequest{}).Code)
		assert.Equal(t, http.StatusUnauthorized, e.post(syncwire.PathFiles, "wrong", syncwire.FilesRequest{}).Code)
	})

	t.Run("rejects a revoked token", func(t *testing.T) {
		e := newEnv(t)
		list, err := e.store.List(t.Context())
		require.NoError(t, err)
		require.NoError(t, e.store.Revoke(t.Context(), list[0].ID, time.Now()))

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("does not echo the token", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodGet, syncwire.PathManifest, "secret-looking-value", nil)

		assert.NotContains(t, rec.Body.String(), "secret-looking-value")
	})

	t.Run("healthz needs no token", func(t *testing.T) {
		e := newEnv(t)

		assert.Equal(t, http.StatusOK, e.do(http.MethodGet, "/v1/healthz", "", nil).Code)
	})

	t.Run("routes carry no machine name", func(t *testing.T) {
		for _, path := range []string{syncwire.PathPush, syncwire.PathManifest, syncwire.PathFiles} {
			assert.NotContains(t, path, alphaName)
			assert.NotContains(t, path, betaName)
		}
	})
}

func TestMethods(t *testing.T) {
	t.Run("push rejects GET", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodGet, syncwire.PathPush, e.alphaTok, nil)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		assert.Equal(t, http.MethodPost, rec.Header().Get("Allow"))
	})

	t.Run("manifest rejects POST", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodPost, syncwire.PathManifest, e.alphaTok, nil)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("rejects unknown JSON fields", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodPost, syncwire.PathPush, e.alphaTok, []byte(`{"lists":"","extra":1}`))

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("responses are JSON", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	})
}

func TestPush(t *testing.T) {
	t.Run("first push creates the repository with the exact tree", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{
			Lists: lists,
			Files: []syncwire.File{withContent("global/b.md", "bravo"), withContent("projects/p/a.md", "alpha")},
		})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		resp := decode[syncwire.PushResponse](t, rec)
		assert.Equal(t, 2, resp.Changed)
		assert.Equal(t, e.git(e.alphaDir, "rev-parse", "refs/heads/main"), resp.Commit)
		assert.Equal(t, []string{"global/b.md", "manifest.json", "projects/p/a.md", "sync.yaml"}, e.treePaths(e.alphaDir))
		assert.Equal(t, "bravo", e.git(e.alphaDir, "show", "refs/heads/main:global/b.md"))
		assert.Equal(t, strings.TrimSpace(lists), e.git(e.alphaDir, "show", "refs/heads/main:sync.yaml"))
		assert.JSONEq(t, `{"version":1,"files":[{"path":"global/b.md","sha256":"`+syncwire.Sum([]byte("bravo"))+`"},{"path":"projects/p/a.md","sha256":"`+syncwire.Sum([]byte("alpha"))+`"}]}`,
			e.git(e.alphaDir, "show", "refs/heads/main:manifest.json"))
		assert.Equal(t, "sync: 2 paths changed", e.git(e.alphaDir, "log", "-1", "--format=%s"))
		assert.Equal(t, "memory-agent <alpha-pc@memory-agent.local>", e.git(e.alphaDir, "log", "-1", "--format=%an <%ae>"))
		assert.Equal(t, "memory-agent <alpha-pc@memory-agent.local>", e.git(e.alphaDir, "log", "-1", "--format=%cn <%ce>"))
	})

	t.Run("writes usage and deletions root files when present", func(t *testing.T) {
		e := newEnv(t)
		usageData, err := usage.File{Version: usage.FormatVersion, Since: "2026-01-01"}.Marshal()
		require.NoError(t, err)
		deletionsData, err := deletions.File{Version: deletions.FormatVersion, Deleted: []deletions.Record{}}.Marshal()
		require.NoError(t, err)
		usageJSON, deletionsJSON := string(usageData), string(deletionsData)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Usage: usageJSON, Deletions: deletionsJSON})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, []string{"deletions.json", "manifest.json", "sync.yaml", "usage.json"}, e.treePaths(e.alphaDir))
	})

	t.Run("second push omits unchanged content", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		first := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "one")}})
		require.Equal(t, http.StatusOK, first.Code)

		rec := e.push(e.alphaTok, syncwire.PushRequest{
			Lists: lists,
			Files: []syncwire.File{omitted("global/a.md", "one"), withContent("global/b.md", "two")},
		})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, 1, decode[syncwire.PushResponse](t, rec).Changed)
		assert.Equal(t, "one", e.git(e.alphaDir, "show", "refs/heads/main:global/a.md"))
		assert.Equal(t, "2", e.commitCount(e.alphaDir))
	})

	t.Run("omitted content the server lacks is a conflict and writes nothing", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{
			Lists: validLists(t),
			Files: []syncwire.File{omitted("global/z.md", "z"), omitted("global/a.md", "a"), withContent("global/k.md", "k")},
		})

		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeMissingContent, Paths: []string{"global/a.md", "global/z.md"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("omitted content with a different hash is a conflict and keeps the head", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		first := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "one")}})
		require.Equal(t, http.StatusOK, first.Code)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{omitted("global/a.md", "other")}})

		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "1", e.commitCount(e.alphaDir))
	})

	t.Run("identical push writes no new commit", func(t *testing.T) {
		e := newEnv(t)
		req := syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "one")}}
		first := decode[syncwire.PushResponse](t, e.push(e.alphaTok, req))

		rec := e.push(e.alphaTok, req)

		require.Equal(t, http.StatusOK, rec.Code)
		again := decode[syncwire.PushResponse](t, rec)
		assert.Equal(t, first.Commit, again.Commit)
		assert.Equal(t, 0, again.Changed)
		assert.Equal(t, "1", e.commitCount(e.alphaDir))
	})

	t.Run("a file removed from the request disappears from the tree", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		first := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "one"), withContent("global/b.md", "two")}})
		require.Equal(t, http.StatusOK, first.Code)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{omitted("global/a.md", "one")}})

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, 1, decode[syncwire.PushResponse](t, rec).Changed)
		assert.Equal(t, []string{"global/a.md", "manifest.json", "sync.yaml"}, e.treePaths(e.alphaDir))
	})

	t.Run("two machines write to their own repositories", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)

		alpha := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "alpha")}})
		beta := e.push(e.betaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/b.md", "beta")}})

		require.Equal(t, http.StatusOK, alpha.Code)
		require.Equal(t, http.StatusOK, beta.Code)
		betaDir := gitserver.ClientDir(e.root, betaName)
		assert.Equal(t, []string{"global/a.md", "manifest.json", "sync.yaml"}, e.treePaths(e.alphaDir))
		assert.Equal(t, []string{"global/b.md", "manifest.json", "sync.yaml"}, e.treePaths(betaDir))
	})

	t.Run("rejects a content hash mismatch", func(t *testing.T) {
		e := newEnv(t)
		content := []byte("one")
		file := syncwire.File{Path: "global/a.md", SHA256: syncwire.Sum([]byte("other")), Content: &content}

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{file}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeHashMismatch, Paths: []string{"global/a.md"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("rejects an invalid path", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("../escape/a.md", "x")}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidPath, Paths: []string{"../escape/a.md"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("rejects a path that is both a file and a directory", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a", "x"), withContent("global/a/b.md", "y")}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.CodeInvalidPath, decode[syncwire.Rejection](t, rec).Code)
	})

	t.Run("rejects an oversize file", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/big.md", strings.Repeat("a", syncwire.MaxFileSize+1))}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeFileTooLarge, Paths: []string{"global/big.md"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("redacts a secret, keeps the push and records trailers", func(t *testing.T) {
		e := newEnv(t)
		token := "gh" + "p_" + strings.Repeat("a", 24)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/b.md", "token: "+token), withContent("global/a.md", token), withContent("global/c.md", "clean")}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		stored := e.git(e.alphaDir, "show", "refs/heads/main:global/a.md")
		assert.Contains(t, stored, "[REDACTED]")
		assert.NotContains(t, stored, token)
		assert.Equal(t, "sync: 3 paths changed", e.git(e.alphaDir, "log", "-1", "--format=%s"))
		assert.Equal(t, "global/a.md\nglobal/b.md", e.git(e.alphaDir, "log", "-1", "--format=%(trailers:key=Redacted,valueonly)"))
		assert.Empty(t, e.git(e.alphaDir, "log", "-1", "--format=%(trailers:key=Cleaned,valueonly)"))
	})

	t.Run("cleans hidden text, keeps the push and records a trailer", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "hello"+string(rune(rightToLeftOverride))+"world")}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		stored := e.git(e.alphaDir, "show", "refs/heads/main:global/a.md")
		assert.NotContains(t, stored, string(rune(rightToLeftOverride)))
		assert.Contains(t, stored, "hello")
		assert.Equal(t, "global/a.md", e.git(e.alphaDir, "log", "-1", "--format=%(trailers:key=Cleaned,valueonly)"))
		assert.Empty(t, e.git(e.alphaDir, "log", "-1", "--format=%(trailers:key=Redacted,valueonly)"))
	})

	t.Run("a file with nothing to scrub has no trailer section", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "plain")}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "sync: 1 paths changed", e.git(e.alphaDir, "log", "-1", "--format=%B"))
	})

	t.Run("an unchanged scrubbed file is not reported again", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		token := "gh" + "p_" + strings.Repeat("a", 24)
		secret := withContent("global/a.md", "token: "+token)
		first := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{secret}})
		require.Equal(t, http.StatusOK, first.Code, first.Body.String())
		assert.Equal(t, "global/a.md", e.git(e.alphaDir, "log", "-1", "--format=%(trailers:key=Redacted,valueonly)"))

		second := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{secret, withContent("global/b.md", "plain")}})

		require.Equal(t, http.StatusOK, second.Code, second.Body.String())
		assert.Equal(t, "2", e.commitCount(e.alphaDir))
		assert.Equal(t, "sync: 1 paths changed", e.git(e.alphaDir, "log", "-1", "--format=%B"))
	})

	t.Run("a scrubbed file is accepted again without content", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		token := "gh" + "p_" + strings.Repeat("a", 24)
		content := "token: " + token
		first := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", content)}})
		require.Equal(t, http.StatusOK, first.Code, first.Body.String())

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{omitted("global/a.md", content)}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "1", e.commitCount(e.alphaDir))
		assert.JSONEq(t, `{"version":1,"files":[{"path":"global/a.md","sha256":"`+syncwire.Sum([]byte(content))+`"}]}`,
			e.git(e.alphaDir, "show", "refs/heads/main:manifest.json"))
	})

	t.Run("rejects invalid lists", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: "send: [unterminated"})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidLists, Paths: []string{"sync.yaml"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("rejects invalid deletions", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Deletions: "not json"})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidDeletions, Paths: []string{"deletions.json"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("rejects invalid usage", func(t *testing.T) {
		e := newEnv(t)

		rec := e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Usage: "not json"})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidUsage, Paths: []string{"usage.json"}}, decode[syncwire.Rejection](t, rec))
		assert.NoDirExists(t, e.alphaDir)
	})

	t.Run("rejects an oversize body", func(t *testing.T) {
		e := newEnv(t)
		body := []byte(`{"lists":"` + strings.Repeat("a", syncwire.MaxRequestSize) + `"}`)

		rec := e.do(http.MethodPost, syncwire.PathPush, e.alphaTok, body)

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.NoDirExists(t, e.alphaDir)
	})
}

const factIndex = "# Memory index\n\nNotes of this project by topic. Read a file in this folder when its subject comes up. This list is generated from the note files and overwritten, so keep knowledge in its own file, not only in a line here.\n\n## other\n- fact.md\n"

func (e *env) pushNotesIndex(token string) {
	e.t.Helper()

	index := machinelayout.NotesIndex("alpha-project")
	req := syncwire.PushRequest{Lists: validLists(e.t), Files: []syncwire.File{withContent(index, "local index\n")}}
	require.Equal(e.t, http.StatusOK, e.push(token, req).Code)
}

func TestManifest(t *testing.T) {
	t.Run("empty knowledge base", func(t *testing.T) {
		e := newEnv(t)

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"version":"","lists":"","files":[],"processed":false,"pending":[]}`, rec.Body.String())
	})

	t.Run("lists machine files with hashes of the converted content and the lists text", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{
			layout.ListsFile():                             "send: []\n",
			layout.Rule("bravo.md"):                        "bravo\n",
			layout.Skill("alpha-skill"):                    "skill\n",
			layout.SkillFile("alpha-skill", "run.sh"):      "echo\n",
			layout.Note("alpha-project", "fact.md"):        "fact\n",
			layout.PlainFile("scripts", "bin/run.sh"):      "plain\n",
			layout.Topic("alpha-topic"):                    "topic\n",
			layout.ArchivedNote("alpha-project", "old.md"): "old\n",
			"notes.md": "root file",
		}, "seed", time.Now())

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		require.Equal(t, http.StatusOK, rec.Code)
		resp := decode[syncwire.ManifestResponse](t, rec)
		assert.Equal(t, head, resp.Version)
		assert.Equal(t, "send: []\n", resp.Lists)
		assert.Equal(t, []syncwire.Entry{
			manifestEntry("global/rules/bravo.md", "bravo\n"),
			manifestEntry("global/skills/alpha-skill/SKILL.md", "skill\n"),
			manifestEntry("global/skills/alpha-skill/run.sh", "echo\n"),
			manifestEntry(machinelayout.NotesIndex("alpha-project"), factIndex),
			manifestEntry(machinelayout.Note("alpha-project", "fact.md"), "fact\n"),
			manifestEntry("roots/scripts/bin/run.sh", "plain\n"),
			manifestEntry("topics/alpha-topic.md", "topic\n"),
		}, resp.Files)
		assert.False(t, resp.Processed)
		assert.Empty(t, resp.Pending)
	})

	t.Run("notes index appears once per project", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{
			layout.Note("alpha-project", "one.md"): "one\n",
			layout.Note("alpha-project", "two.md"): "two\n",
			layout.Note("beta-project", "one.md"):  "one\n",
		}, "seed", time.Now())

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		indexes := 0
		for _, entry := range resp.Files {
			if strings.HasSuffix(entry.Path, "/"+machinelayout.NotesIndexName()) {
				indexes++
			}
		}
		assert.Equal(t, 2, indexes)
	})

	t.Run("a malformed store entry does not break the others", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{
			layout.Rule("good.md"): "body\n",
			layout.Rule("bad.md"):  "---\ntype: a\n  more\n---\nbody\n",
		}, "seed", time.Now())

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []syncwire.Entry{manifestEntry("global/rules/good.md", "body\n")}, decode[syncwire.ManifestResponse](t, rec).Files)
	})

	t.Run("follows a new knowledge base head", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "first", time.Now())
		require.Equal(t, http.StatusOK, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil).Code)
		second := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "two"}, "second", time.Now())

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.Equal(t, second, resp.Version)
		assert.Equal(t, syncwire.Sum([]byte("two")), resp.Files[0].SHA256)
	})

	t.Run("lists a derived file the machine holds and the store has no note for", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		e.pushNotesIndex(e.alphaTok)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.Equal(t, []syncwire.Entry{
			manifestEntry("global/rules/a.md", "one"),
			manifestEntry(machinelayout.NotesIndex("alpha-project"), "# Memory index\n"),
		}, resp.Files)
	})

	t.Run("a derived file the store renders is listed once", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Note("alpha-project", "fact.md"): "fact\n"}, "seed", time.Now())
		e.pushNotesIndex(e.alphaTok)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.Equal(t, []syncwire.Entry{
			manifestEntry(machinelayout.NotesIndex("alpha-project"), factIndex),
			manifestEntry(machinelayout.Note("alpha-project", "fact.md"), "fact\n"),
		}, resp.Files)
	})

	t.Run("another machine does not get a derived file it does not hold", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		e.pushNotesIndex(e.alphaTok)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.betaTok, nil))

		assert.Equal(t, []syncwire.Entry{manifestEntry("global/rules/a.md", "one")}, resp.Files)
	})

	t.Run("a machine with only an ordinary file gets no derived file", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		require.Equal(t, http.StatusOK, e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/rules/b.md", "two")}}).Code)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.Equal(t, []syncwire.Entry{manifestEntry("global/rules/a.md", "one")}, resp.Files)
	})

	t.Run("empty knowledge base lists no derived file", func(t *testing.T) {
		e := newEnv(t)
		e.pushNotesIndex(e.alphaTok)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.Empty(t, resp.Files)
	})

	t.Run("machine without a repository is not processed", func(t *testing.T) {
		e := newEnv(t)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.betaTok, nil))

		assert.False(t, resp.Processed)
		assert.Empty(t, resp.Pending)
	})

	t.Run("repository without marker is not processed", func(t *testing.T) {
		e := newEnv(t)
		require.Equal(t, http.StatusOK, e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "one")}}).Code)

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.False(t, resp.Processed)
		assert.Empty(t, resp.Pending)
	})

	t.Run("marker makes it processed and lists pending paths", func(t *testing.T) {
		e := newEnv(t)
		lists := validLists(t)
		first := decode[syncwire.PushResponse](t, e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "one")}}))
		e.git(e.alphaDir, "update-ref", intake.MarkerRef, first.Commit)

		processed := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))
		require.True(t, processed.Processed)
		assert.Empty(t, processed.Pending)

		require.Equal(t, http.StatusOK, e.push(e.alphaTok, syncwire.PushRequest{Lists: lists, Files: []syncwire.File{withContent("global/a.md", "one"), withContent("global/c.md", "three")}}).Code)

		pending := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))
		assert.True(t, pending.Processed)
		assert.Equal(t, []string{"global/c.md"}, pending.Pending)
	})

	t.Run("held files are pending even when the marker equals the head", func(t *testing.T) {
		e := newEnv(t)
		first := decode[syncwire.PushResponse](t, e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "one")}}))
		e.git(e.alphaDir, "update-ref", intake.MarkerRef, first.Commit)
		held := []intake.HeldFile{{Path: "global/z.md", Reason: "r"}, {Path: "global/a.md", Reason: "r"}, {Path: "global/z.md", Reason: "r"}}
		require.NoError(t, intake.WriteHeld(t.Context(), e.root, alphaName, "", held))

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.True(t, resp.Processed)
		assert.Equal(t, []string{"global/a.md", "global/z.md"}, resp.Pending)
	})

	t.Run("a corrupt held list fails the manifest closed", func(t *testing.T) {
		e := newEnv(t)
		require.Equal(t, http.StatusOK, e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "one")}}).Code)
		corrupt := filepath.Join(t.TempDir(), "held.json")
		require.NoError(t, os.WriteFile(corrupt, []byte("not json"), 0o600))
		e.git(e.alphaDir, "update-ref", intake.HeldRef, e.git(e.alphaDir, "hash-object", "-w", corrupt))

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"Internal Server Error"}`, rec.Body.String())
	})

	t.Run("held files are pending without a marker", func(t *testing.T) {
		e := newEnv(t)
		require.Equal(t, http.StatusOK, e.push(e.alphaTok, syncwire.PushRequest{Lists: validLists(t), Files: []syncwire.File{withContent("global/a.md", "one")}}).Code)
		require.NoError(t, intake.WriteHeld(t.Context(), e.root, alphaName, "", []intake.HeldFile{{Path: "global/a.md", Reason: "r"}}))

		resp := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		assert.False(t, resp.Processed)
		assert.Equal(t, []string{"global/a.md"}, resp.Pending)
	})
}

func TestFiles(t *testing.T) {
	t.Run("returns converted content and hashes equal to the manifest", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one", layout.Rule("b.md"): "two"}, "seed", time.Now())
		manifest := decode[syncwire.ManifestResponse](t, e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil))

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{"global/rules/b.md", "global/rules/a.md"}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		resp := decode[syncwire.FilesResponse](t, rec)
		require.Len(t, resp.Files, 2)
		assert.Equal(t, "global/rules/b.md", resp.Files[0].Path)
		assert.Equal(t, syncwire.Sum([]byte("two")), resp.Files[0].SHA256)
		assert.Equal(t, "two", string(*resp.Files[0].Content))
		assert.Equal(t, "one", string(*resp.Files[1].Content))
		assert.Equal(t, manifest.Files[0].SHA256, resp.Files[1].SHA256)
		assert.Equal(t, manifest.Files[1].SHA256, resp.Files[0].SHA256)
	})

	t.Run("serves the derived notes index", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Note("alpha-project", "fact.md"): "fact\n"}, "seed", time.Now())

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{machinelayout.NotesIndex("alpha-project")}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, factIndex, string(*decode[syncwire.FilesResponse](t, rec).Files[0].Content))
	})

	t.Run("serves a derived file the machine holds and the store has no note for", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		e.pushNotesIndex(e.alphaTok)

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{machinelayout.NotesIndex("alpha-project"), "global/rules/a.md"}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		resp := decode[syncwire.FilesResponse](t, rec)
		require.Len(t, resp.Files, 2)
		assert.Equal(t, "# Memory index\n", string(*resp.Files[0].Content))
		assert.Equal(t, syncwire.Sum([]byte("# Memory index\n")), resp.Files[0].SHA256)
		assert.Equal(t, "one", string(*resp.Files[1].Content))
	})

	t.Run("rejects a derived file for a machine that does not hold it", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		e.pushNotesIndex(e.alphaTok)

		rec := e.post(syncwire.PathFiles, e.betaTok, syncwire.FilesRequest{Version: head, Paths: []string{machinelayout.NotesIndex("alpha-project")}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidPath, Paths: []string{machinelayout.NotesIndex("alpha-project")}}, decode[syncwire.Rejection](t, rec))
	})

	t.Run("an older version is still served after the head moved", func(t *testing.T) {
		e := newEnv(t)
		first := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "first", time.Now())
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "two"}, "second", time.Now())

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: first, Paths: []string{"global/rules/a.md"}})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "one", string(*decode[syncwire.FilesResponse](t, rec).Files[0].Content))
	})

	t.Run("rejects a store path and an archived note as missing", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.ArchivedNote("alpha-project", "old.md"): "old"}, "seed", time.Now())

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{layout.ArchivedNote("alpha-project", "old.md")}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidPath, Paths: []string{layout.ArchivedNote("alpha-project", "old.md")}}, decode[syncwire.Rejection](t, rec))
	})

	t.Run("rejects an unknown version", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: strings.Repeat("a", 40), Paths: []string{"global/a.md"}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeUnknownVersion, Paths: []string{}}, decode[syncwire.Rejection](t, rec))
	})

	t.Run("rejects a malformed version", func(t *testing.T) {
		e := newEnv(t)

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: "main", Paths: []string{"global/a.md"}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.CodeUnknownVersion, decode[syncwire.Rejection](t, rec).Code)
	})

	t.Run("rejects missing paths", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{"global/rules/z.md", "global/rules/a.md", "global/rules/y.md"}})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.Rejection{Code: syncwire.CodeInvalidPath, Paths: []string{"global/rules/y.md", "global/rules/z.md"}}, decode[syncwire.Rejection](t, rec))
	})

	t.Run("rejects too many paths", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{layout.Rule("a.md"): "one"}, "seed", time.Now())
		paths := make([]string, 0, syncwire.MaxFilesPerGet+1)
		for i := range syncwire.MaxFilesPerGet + 1 {
			paths = append(paths, fmt.Sprintf("global/f%d.md", i))
		}

		rec := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: paths})

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Equal(t, syncwire.CodeInvalidPath, decode[syncwire.Rejection](t, rec).Code)
	})
}

func TestStoreNotMigrated(t *testing.T) {
	const legacyInstructions = "global/CLAUDE.md"
	const unplacedLegacyFile = "global/commands/x.md"

	t.Run("legacy store is refused by manifest and files", func(t *testing.T) {
		e := newEnv(t)
		head := gittest.CommitFiles(t, e.canonical, map[string]string{legacyInstructions: "instructions\n"}, "seed", time.Now())

		manifest := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)
		files := e.post(syncwire.PathFiles, e.alphaTok, syncwire.FilesRequest{Version: head, Paths: []string{legacyInstructions}})

		assert.Equal(t, http.StatusServiceUnavailable, manifest.Code)
		assert.JSONEq(t, `{"error":"Service Unavailable"}`, manifest.Body.String())
		assert.Equal(t, http.StatusServiceUnavailable, files.Code)
	})

	t.Run("migrated store with an unplaced legacy file is served", func(t *testing.T) {
		e := newEnv(t)
		gittest.CommitFiles(t, e.canonical, map[string]string{
			layout.Rule("a.md"): "rule\n",
			unplacedLegacyFile:  "command\n",
		}, "seed", time.Now())

		rec := e.do(http.MethodGet, syncwire.PathManifest, e.alphaTok, nil)

		require.Equal(t, http.StatusOK, rec.Code)
		resp := decode[syncwire.ManifestResponse](t, rec)
		assert.Equal(t, []syncwire.Entry{manifestEntry("global/rules/a.md", "rule\n")}, resp.Files)
	})
}
