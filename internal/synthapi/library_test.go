package synthapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/library"
	"claude-memory-sync/internal/llm"
)

const (
	ruleFilePath = "global/rules/git.md"
	ruleText     = "---\nname: git\n---\nold\n"
	ruleHash     = "abc123"
)

func libraryReader() *MockLibrary {
	return &MockLibrary{ReadFunc: func(_ context.Context, p string) (library.Document, error) {
		return library.Document{Path: p, Content: ruleText, SHA256: ruleHash}, nil
	}}
}

func promptSettings() *MockSettings {
	return &MockSettings{PromptFunc: func(_ context.Context, _ string) (string, error) { return "SYSTEM", nil }}
}

func llmReply(reply string) *MockLLM {
	return &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) { return reply, nil }}
}

func TestListLibrary(t *testing.T) {
	t.Run("returns the listing with the contract field names", func(t *testing.T) {
		lib := &MockLibrary{ListFunc: func(_ context.Context) (library.Listing, error) {
			return library.Listing{AlwaysLoadedBytes: 12, Files: []library.Entry{{
				Path: ruleFilePath, Kind: library.KindRule, Name: "git", Bytes: 12, Lines: 2, Scope: library.ScopeAlways, Paths: []string{},
			}}}, nil
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodGet, "/api/library", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"always_loaded_bytes":12,"files":[{"path":"global/rules/git.md","kind":"rule","name":"git","description":"","bytes":12,"lines":2,"scope":"always","paths":[],"uses":0,"pending_proposal":false}]}`, rec.Body.String())
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		lib := &MockLibrary{ListFunc: func(_ context.Context) (library.Listing, error) {
			return library.Listing{}, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodGet, "/api/library", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestGetLibraryFile(t *testing.T) {
	t.Run("returns path, content and hash", func(t *testing.T) {
		rec := do(t, New(Deps{Library: libraryReader()}), http.MethodGet, "/api/library/file?path=global/rules/git.md", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"path":"global/rules/git.md","content":"---\nname: git\n---\nold\n","sha256":"abc123"}`, rec.Body.String())
	})

	t.Run("unknown file is 404", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrNotFound, "file not found")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodGet, "/api/library/file?path=global/rules/none.md", "")

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("path not allowed is 422", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrValidation, "not allowed")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodGet, "/api/library/file?path=archive/x.md", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("missing path is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Library: &MockLibrary{}}), http.MethodGet, "/api/library/file", "")

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})
}

func TestChatLibrary(t *testing.T) {
	t.Run("assembles the prompt exactly", func(t *testing.T) {
		st := promptSettings()
		lm := llmReply("hello")
		body := `{"path":"global/rules/git.md","message":"now?","model":"opus","history":[{"role":"user","content":"hi"},{"role":"assistant","content":"yo"}]}`
		rec := do(t, New(Deps{Library: libraryReader(), Settings: st, LLM: lm}), http.MethodPost, "/api/library/chat", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"reply":"hello"}`, rec.Body.String())
		want := "SYSTEM\n\n=== file: global/rules/git.md ===\n" + ruleText + "\n\n=== conversation ===\n[user]\nhi\n[assistant]\nyo\n[user]\nnow?\n\n[assistant]"
		require.Len(t, lm.RunCalls(), 1)
		assert.Equal(t, want, lm.RunCalls()[0].Req.Prompt)
		assert.Equal(t, "opus", lm.RunCalls()[0].Req.Model)
		assert.Equal(t, "library-chat", st.PromptCalls()[0].Name)
	})

	t.Run("invalid model is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Library: libraryReader(), Settings: promptSettings(), LLM: llmReply("x")}), http.MethodPost, "/api/library/chat", `{"path":"global/rules/git.md","message":"m","model":"gpt","history":[]}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("unknown file is 404", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrNotFound, "file not found")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPost, "/api/library/chat", `{"path":"global/rules/none.md","message":"m","model":"haiku","history":[]}`)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("llm upstream error is 502", func(t *testing.T) {
		lm := &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "claude failed")
		}}
		rec := do(t, New(Deps{Library: libraryReader(), Settings: promptSettings(), LLM: lm}), http.MethodPost, "/api/library/chat", `{"path":"global/rules/git.md","message":"m","model":"haiku","history":[]}`)

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestReviseLibrary(t *testing.T) {
	const body = `{"path":"global/rules/git.md","model":"sonnet","history":[{"role":"user","content":"shorten it"}]}`

	t.Run("returns the proposed file, its base hash and the diff", func(t *testing.T) {
		lib := libraryReader()
		lib.DiffFunc = func(_ context.Context, _, _, _ string) (string, error) { return "DIFF", nil }
		st := promptSettings()
		lm := llmReply("```markdown\n---\nname: git\n---\nnew\n\n\n```")
		rec := do(t, New(Deps{Library: lib, Settings: st, LLM: lm}), http.MethodPost, "/api/library/revision", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"content":"---\nname: git\n---\nnew\n","base_sha256":"abc123","diff":"DIFF"}`, rec.Body.String())
		want := "SYSTEM\n\n=== file: global/rules/git.md ===\n" + ruleText + "\n\n=== conversation ===\n[user]\nshorten it\n\n[assistant]"
		assert.Equal(t, want, lm.RunCalls()[0].Req.Prompt)
		assert.Equal(t, "library-revise", st.PromptCalls()[0].Name)
		require.Len(t, lib.DiffCalls(), 1)
		assert.Equal(t, ruleText, lib.DiffCalls()[0].OldContent)
	})

	t.Run("an answer without a fence gets exactly one trailing newline", func(t *testing.T) {
		lib := libraryReader()
		lib.DiffFunc = func(_ context.Context, _, _, _ string) (string, error) { return "", nil }
		rec := do(t, New(Deps{Library: lib, Settings: promptSettings(), LLM: llmReply("plain text")}), http.MethodPost, "/api/library/revision", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"content":"plain text\n"`)
	})

	t.Run("an answer identical to the file is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Library: libraryReader(), Settings: promptSettings(), LLM: llmReply(ruleText)}), http.MethodPost, "/api/library/revision", body)

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "the revision changes nothing")
	})

	t.Run("an empty history is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Library: libraryReader(), Settings: promptSettings(), LLM: llmReply("x")}), http.MethodPost, "/api/library/revision", `{"path":"global/rules/git.md","model":"sonnet","history":[]}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("unknown file is 404", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrNotFound, "file not found")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPost, "/api/library/revision", body)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("llm upstream error is 502", func(t *testing.T) {
		lm := &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "claude failed")
		}}
		rec := do(t, New(Deps{Library: libraryReader(), Settings: promptSettings(), LLM: lm}), http.MethodPost, "/api/library/revision", body)

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestSaveLibraryFile(t *testing.T) {
	const body = `{"path":"global/rules/git.md","content":"new\n","base_sha256":"abc123","reason":"tidy"}`

	t.Run("passes the request on and wraps the change", func(t *testing.T) {
		lib := &MockLibrary{SaveFunc: func(_ context.Context, req library.SaveRequest) (changes.Change, error) {
			return changes.Change{ID: "c1", Summary: "edited " + req.Path}, nil
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":{"id":"c1"`)
		require.Len(t, lib.SaveCalls(), 1)
		assert.Equal(t, library.SaveRequest{Path: ruleFilePath, Content: "new\n", BaseSHA256: "abc123", Reason: "tidy"}, lib.SaveCalls()[0].Req)
	})

	t.Run("reason is optional", func(t *testing.T) {
		lib := &MockLibrary{SaveFunc: func(_ context.Context, _ library.SaveRequest) (changes.Change, error) {
			return changes.Change{ID: "c1"}, nil
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", `{"path":"global/rules/git.md","content":"new\n","base_sha256":"abc123"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, lib.SaveCalls()[0].Req.Reason)
	})

	t.Run("a reason over 200 characters is 422", func(t *testing.T) {
		lib := &MockLibrary{}
		long := make([]byte, 201)
		for i := range long {
			long[i] = 'a'
		}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", `{"path":"global/rules/git.md","content":"new\n","base_sha256":"abc123","reason":"`+string(long)+`"}`)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, lib.SaveCalls())
	})

	t.Run("stale base is 409", func(t *testing.T) {
		lib := &MockLibrary{SaveFunc: func(_ context.Context, _ library.SaveRequest) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrConflict, "the file changed since it was loaded")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", body)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "the file changed since it was loaded")
	})

	t.Run("validation failure is 422", func(t *testing.T) {
		lib := &MockLibrary{SaveFunc: func(_ context.Context, _ library.SaveRequest) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrValidation, "secret pattern detected in content")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", body)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("missing file is 404", func(t *testing.T) {
		lib := &MockLibrary{SaveFunc: func(_ context.Context, _ library.SaveRequest) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrNotFound, "file not found")
		}}
		rec := do(t, New(Deps{Library: lib}), http.MethodPut, "/api/library/file", body)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
