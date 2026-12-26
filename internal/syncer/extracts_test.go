package syncer

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
)

const (
	alphaSlug    = "-home-alice-alpha-project"
	alphaKey     = "HOME-alpha-project"
	firstUUID    = "11111111-1111-4111-8111-111111111111"
	secondUUID   = "22222222-2222-4222-8222-222222222222"
	thirdUUID    = "33333333-3333-4333-8333-333333333333"
	oldAge       = 2 * time.Hour
	olderAge     = 3 * time.Hour
	youngAge     = 5 * time.Minute
	alphaMainLog = alphaSlug + "/" + firstUUID + ".jsonl"
	keyPrefix    = "claude/projects/"
)

type extractServer struct {
	mu        sync.Mutex
	server    *httptest.Server
	requests  []syncwire.ExtractRequest
	auth      []string
	statuses  map[string]int
	response  syncwire.ExtractResponse
	onRequest func()
}

func newExtractServer(t *testing.T) *extractServer {
	t.Helper()
	s := &extractServer{statuses: map[string]int{}, response: syncwire.ExtractResponse{Stored: true}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+syncwire.PathExtracts, func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		var req syncwire.ExtractRequest
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		s.requests = append(s.requests, req)
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		if s.onRequest != nil {
			s.onRequest()
		}
		if status, ok := s.statuses[req.Session]; ok {
			w.WriteHeader(status)
			assert.NoError(t, json.NewEncoder(w).Encode(syncwire.Rejection{Code: syncwire.CodeInvalidExtract, Paths: []string{}}))
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(s.response))
	})
	s.server = httptest.NewServer(mux)
	t.Cleanup(s.server.Close)
	return s
}

func (s *extractServer) sessions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := make([]string, 0, len(s.requests))
	for _, req := range s.requests {
		sessions = append(sessions, req.Session)
	}
	return sessions
}

func extractsConfig(cfg Config, patterns string) string {
	return claudeConfig(cfg, "local", defaultIncludes, defaultIncludes) + "    sessions:\n      include: " + patterns + "\n"
}

func newExtractAgent(t *testing.T, patterns string) (*Agent, Config, *extractServer) {
	t.Helper()
	cfg, _ := newTestConfig(t, "-home-alice")
	srv := newExtractServer(t)
	cfg.ServerURL = srv.server.URL
	writeConfig(t, cfg, extractsConfig(cfg, patterns))
	return New(cfg), cfg, srv
}

func userRecord(t *testing.T, text string) string {
	t.Helper()
	line, err := json.Marshal(map[string]any{"type": "user", "uuid": text, "timestamp": "2026-01-02T03:04:05Z", "message": map[string]any{"content": text}})
	require.NoError(t, err)
	return string(line) + "\n"
}

func writeExtractLog(t *testing.T, cfg Config, rel, content string, age time.Duration) string {
	t.Helper()
	path := filepath.Join(cfg.ClaudeDir, "projects", filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	stamp := time.Now().Add(-age)
	require.NoError(t, os.Chtimes(path, stamp, stamp))
	return path
}

func alphaRel(session string) string {
	return alphaSlug + "/" + session + ".jsonl"
}

func sentTexts(t *testing.T, content []byte) string {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(content))
	require.NoError(t, err)
	var texts []string
	for entry, err := range sessionextract.ReadEntries(reader) {
		require.NoError(t, err)
		texts = append(texts, entry.Text)
	}
	return strings.Join(texts, "\n")
}

func recordedLogs(t *testing.T, cfg Config) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cfg.StateDir, extractStateFile))
	require.NoError(t, err)
	var state extractState
	require.NoError(t, json.Unmarshal(data, &state))
	assert.Equal(t, extractStateVersion, state.Version)
	rels := make([]string, 0, len(state.Logs))
	for key := range state.Logs {
		rel, found := strings.CutPrefix(key, keyPrefix)
		assert.True(t, found, key)
		rels = append(rels, rel)
	}
	return rels
}

func TestSendExtracts(t *testing.T) {
	ctx := context.Background()

	t.Run("is off by default", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		srv := newExtractServer(t)
		cfg.ServerURL = srv.server.URL
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)

		require.NoError(t, New(cfg).SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, extractStateFile))
	})

	t.Run("does nothing without a claude root", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeConfig(t, cfg, "roots: {}\n")

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
	})

	t.Run("sends only the projects a pattern selects", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, "[HOME-alpha-*]")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		writeExtractLog(t, cfg, "-home-alice-beta/"+secondUUID+".jsonl", userRecord(t, "other"), oldAge)
		writeExtractLog(t, cfg, "-home-bob-alpha-project/"+thirdUUID+".jsonl", userRecord(t, "foreign"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, alphaKey, srv.requests[0].Project)
		assert.Equal(t, "main", srv.requests[0].Log)
		assert.Equal(t, "claude", srv.requests[0].Tool)
		assert.Equal(t, []string{"Bearer " + testToken}, srv.auth)
	})

	t.Run("names a subagent log after its file", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaSlug+"/"+firstUUID+"/subagents/agent-a1_b-2.jsonl", userRecord(t, "hello"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, "agent-a1_b-2", srv.requests[0].Log)
	})

	t.Run("ignores foreign path shapes", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaSlug+"/notes.jsonl", userRecord(t, "a"), oldAge)
		writeExtractLog(t, cfg, alphaSlug+"/"+firstUUID+"/other/agent-a.jsonl", userRecord(t, "b"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
	})

	t.Run("lets a log younger than the quiet period wait", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), youngAge)

		require.NoError(t, agent.SendExtracts(ctx))
		assert.Empty(t, srv.sessions())

		agent.now = func() time.Time { return time.Now().Add(extractQuietPeriod) }
		require.NoError(t, agent.SendExtracts(ctx))
		assert.Equal(t, []string{firstUUID}, srv.sessions())
	})

	t.Run("sends gzip JSON lines without secrets", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		secret := "ghp_" + "a1B2c3D4e5F6g7H8i9J0" + "k1L2m3N4o5P6q7R8"
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello from alice "+secret), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.requests, 1)
		text := sentTexts(t, srv.requests[0].Content)
		assert.Contains(t, text, "hello from alice")
		assert.NotContains(t, text, secret)
	})

	t.Run("replaces the agent token found in a log", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "use "+testToken+" now"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.requests, 1)
		assert.NotContains(t, sentTexts(t, srv.requests[0].Content), testToken)
	})

	t.Run("does not send an unchanged log again", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, New(cfg).SendExtracts(ctx))

		assert.Len(t, srv.sessions(), 1)
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("sends a grown log again as a whole", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first")+userRecord(t, "second"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.requests, 2)
		assert.Equal(t, "first\nsecond", sentTexts(t, srv.requests[1].Content))
	})

	t.Run("records a log without entries and sends nothing", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, `{"type":"summary"}`+"\n", oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("sends nothing for a headless log and does not read it again", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		line := `{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:05Z","entrypoint":"sdk-cli","message":{"content":"hello"}}`
		path := writeExtractLog(t, cfg, alphaMainLog, line+"\n", oldAge)
		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, os.Chmod(path, 0o000))

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("does not send a log that changes while the run reads the logs", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		path := writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.onRequest = func() {
			assert.NoError(t, os.WriteFile(path, []byte(userRecord(t, "second")+userRecord(t, "more")), 0o600))
		}

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, []string{alphaRel(firstUUID)}, recordedLogs(t, cfg))
	})

	t.Run("records a rejected log and goes on", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.statuses[firstUUID] = http.StatusUnprocessableEntity
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		assert.ElementsMatch(t, []string{alphaRel(firstUUID), alphaRel(secondUUID)}, recordedLogs(t, cfg))
		assert.Contains(t, logs.String(), "session extract rejected")
	})

	t.Run("records a log refused as too large and goes on", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.statuses[firstUUID] = http.StatusRequestEntityTooLarge

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		assert.ElementsMatch(t, []string{alphaRel(firstUUID), alphaRel(secondUUID)}, recordedLogs(t, cfg))
	})

	t.Run("stops on a server error and keeps the state", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), olderAge)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.statuses[secondUUID] = http.StatusInternalServerError

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		assert.ElementsMatch(t, []string{alphaRel(firstUUID), alphaRel(secondUUID)}, recordedLogs(t, cfg))
	})

	t.Run("stops on a 404 from an older server", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.statuses[firstUUID] = http.StatusNotFound

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, []string{alphaRel(firstUUID)}, recordedLogs(t, cfg))
	})

	t.Run("sends the next log when the oldest one always fails", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.statuses[firstUUID] = http.StatusInternalServerError

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)
		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assert.Equal(t, []string{firstUUID, secondUUID, firstUUID}, srv.sessions())
	})

	t.Run("takes failing logs in turn and lets a healthy one through", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.statuses[firstUUID] = http.StatusInternalServerError
		srv.statuses[secondUUID] = http.StatusInternalServerError

		require.Error(t, agent.SendExtracts(ctx))
		require.Error(t, agent.SendExtracts(ctx))
		require.Error(t, agent.SendExtracts(ctx))
		require.Error(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID, thirdUUID, firstUUID, secondUUID}, srv.sessions())
	})

	t.Run("forgets the failure after a success", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		srv.statuses[firstUUID] = http.StatusInternalServerError
		require.Error(t, agent.SendExtracts(ctx))
		delete(srv.statuses, firstUUID)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, firstUUID}, srv.sessions())
		data, err := os.ReadFile(filepath.Join(cfg.StateDir, extractStateFile))
		require.NoError(t, err)
		assert.NotContains(t, string(data), "failed_at")
	})

	t.Run("reports the entries the agent left out", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		call := `{"type":"assistant","uuid":"a1","timestamp":"2026-01-02T03:04:05Z","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"printenv"}}]}}`
		output := `{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:06Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ALICE=1"}]}}`
		writeExtractLog(t, cfg, alphaMainLog, call+"\n"+output+"\n", oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.requests, 1)
		assert.Equal(t, 1, srv.requests[0].Dropped)
	})

	t.Run("goes on after a log that cannot be read", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		locked := writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		require.NoError(t, os.Chmod(locked, 0o000))
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, []string{secondUUID}, srv.sessions())
		assert.Equal(t, []string{alphaRel(secondUUID)}, recordedLogs(t, cfg))
	})

	t.Run("drops the records of removed logs", func(t *testing.T) {
		agent, cfg, _ := newExtractAgent(t, `["*"]`)
		path := writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), oldAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, os.Remove(path))

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{alphaRel(secondUUID)}, recordedLogs(t, cfg))
	})

	t.Run("starts no new log after the budget and sends the rest later", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		clock := time.Now()
		agent.now = func() time.Time { return clock }
		srv.onRequest = func() { clock = clock.Add(extractSendBudget) }
		srv.response = syncwire.ExtractResponse{Stored: false, Entries: 1, Dropped: 3}
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Contains(t, logs.String(), "sent=1 not_stored=1 dropped_entries=3 waiting=1")

		require.NoError(t, agent.SendExtracts(ctx))
		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
	})

	t.Run("starts empty on a corrupt state file", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), []byte("{"), 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.sessions(), 1)
		assert.Contains(t, logs.String(), "extract state is unreadable")
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("starts empty on a state of version 1", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		path := writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		info, err := os.Stat(path)
		require.NoError(t, err)
		old, err := json.Marshal(extractState{Version: 1, Logs: map[string]extractRecord{keyPrefix + alphaMainLog: {Size: info.Size(), ModTime: info.ModTime()}}})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), old, 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.sessions(), 1)
		assert.Contains(t, logs.String(), "level=INFO msg=\"extract state has an older format, sending all sessions once more\"")
		assert.NotContains(t, logs.String(), "extract state is unreadable")
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("reports an older state once when nothing is due", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), youngAge)
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), []byte(`{"version":1,"logs":{}}`), 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
		assert.Equal(t, 1, strings.Count(logs.String(), "extract state has an older format"))
		assert.Empty(t, recordedLogs(t, cfg))
	})

	t.Run("warns once about a state of a newer version", func(t *testing.T) {
		agent, cfg, _ := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), youngAge)
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), []byte(`{"version":3,"logs":{}}`), 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, 1, strings.Count(logs.String(), "level=WARN msg=\"extract state is unreadable"))
		assert.Empty(t, recordedLogs(t, cfg))
	})

	t.Run("does not read the state without session patterns", func(t *testing.T) {
		agent, cfg, _ := newExtractAgent(t, "[]")
		path := filepath.Join(cfg.StateDir, extractStateFile)
		require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"logs":{}}`), 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, logs.String())
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.JSONEq(t, `{"version":1,"logs":{}}`, string(data))
	})

	t.Run("does not send a project the lists exclude", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, "[\"*\"]\n      exclude: [HOME-beta]")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		writeExtractLog(t, cfg, "-home-alice-beta/"+secondUUID+".jsonl", userRecord(t, "other"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID}, srv.sessions())
	})

	t.Run("sends nothing and fails on the old extracts key every cycle", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeConfig(t, cfg, claudeConfig(cfg, "local", defaultIncludes, defaultIncludes)+"extracts:\n  projects: [\"*\"]\n")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)

		first := agent.SendExtracts(ctx)
		second := agent.SendExtracts(ctx)

		require.ErrorIs(t, first, domain.ErrValidation)
		require.ErrorContains(t, first, "moved to sessions")
		require.ErrorIs(t, second, domain.ErrValidation)
		assert.Empty(t, srv.sessions())
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, extractStateFile))
	})

	t.Run("ignores the old extracts key when a root has session patterns", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeConfig(t, cfg, extractsConfig(cfg, `["*"]`)+"extracts:\n  projects: [HOME-beta]\n")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID}, srv.sessions())
	})

	t.Run("keeps the records of a root without session patterns", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeConfig(t, cfg, extractsConfig(cfg, "[]"))
		require.NoError(t, agent.SendExtracts(ctx))
		writeConfig(t, cfg, extractsConfig(cfg, `["*"]`))

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.sessions(), 1)
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("keeps the records when the logs cannot be listed", func(t *testing.T) {
		agent, cfg, _ := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))
		projects := filepath.Join(cfg.ClaudeDir, "projects")
		require.NoError(t, os.Chmod(projects, 0o000))
		t.Cleanup(func() { assert.NoError(t, os.Chmod(projects, 0o700)) })

		require.Error(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})
}

func TestListSessionLogs(t *testing.T) {
	ctx := context.Background()
	everything := synclist.Rules{Include: []string{"*"}}

	t.Run("lists every root with patterns under its own name", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		other := Config{ClaudeDir: t.TempDir()}
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "one"), oldAge)
		writeExtractLog(t, other, alphaRel(secondUUID), userRecord(t, "two"), oldAge)
		roots := rootSet{
			client: synclist.Client{Roots: map[string]synclist.Root{
				"claude": {Kind: synclist.KindClaude, Sessions: everything},
				"second": {Kind: synclist.KindClaude, Sessions: everything},
			}},
			paths: map[string]string{"claude": cfg.ClaudeDir, "second": other.ClaudeDir},
		}

		got, err := New(cfg).listSessionLogs(ctx, roots)

		require.NoError(t, err)
		require.Len(t, got.selected, 2)
		assert.Equal(t, keyPrefix+alphaMainLog, got.selected[0].key)
		assert.Equal(t, "second/projects/"+alphaRel(secondUUID), got.selected[1].key)
		assert.Equal(t, filepath.Join(other.ClaudeDir, "projects", filepath.FromSlash(alphaRel(secondUUID))), got.selected[1].path)
		assert.Len(t, got.listed, 2)
	})

	t.Run("does not list a root without session patterns", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "one"), oldAge)
		roots := rootSet{
			client: synclist.Client{Roots: map[string]synclist.Root{"claude": {Kind: synclist.KindClaude}}},
			paths:  map[string]string{"claude": cfg.ClaudeDir},
		}

		got, err := New(cfg).listSessionLogs(ctx, roots)

		require.NoError(t, err)
		assert.Empty(t, got.selected)
		assert.Empty(t, got.listed)
	})

	t.Run("lists but does not select an excluded project", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "one"), oldAge)
		sessions := synclist.Rules{Include: []string{"*"}, Exclude: []string{alphaKey}}
		roots := rootSet{
			client: synclist.Client{Roots: map[string]synclist.Root{"claude": {Kind: synclist.KindClaude, Sessions: sessions}}},
			paths:  map[string]string{"claude": cfg.ClaudeDir},
		}

		got, err := New(cfg).listSessionLogs(ctx, roots)

		require.NoError(t, err)
		assert.Empty(t, got.selected)
		assert.Equal(t, map[string]bool{keyPrefix + alphaMainLog: true}, got.listed["claude"])
	})

	t.Run("warns for a tool without a reader and goes on", func(t *testing.T) {
		cfg, _ := newTestConfig(t, "-home-alice")
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "one"), oldAge)
		roots := rootSet{
			client: synclist.Client{Roots: map[string]synclist.Root{
				"another": {Kind: synclist.KindPlain, Sessions: everything},
				"claude":  {Kind: synclist.KindClaude, Sessions: everything},
			}},
			paths: map[string]string{"another": t.TempDir(), "claude": cfg.ClaudeDir},
		}
		logs := captureLogs(t)

		got, err := New(cfg).listSessionLogs(ctx, roots)

		require.NoError(t, err)
		assert.Len(t, got.selected, 1)
		assert.Contains(t, logs.String(), "no session reader for this tool, sending nothing")
		assert.Contains(t, logs.String(), "root=another kind=plain")
	})
}

func TestAPIClientExtract(t *testing.T) {
	ctx := context.Background()

	t.Run("returns the response", func(t *testing.T) {
		srv := newExtractServer(t)
		srv.response = syncwire.ExtractResponse{Stored: true, Entries: 2, Dropped: 1}
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		got, err := client.extract(ctx, syncwire.ExtractRequest{Session: firstUUID})

		require.NoError(t, err)
		assert.Equal(t, srv.response, got)
	})

	t.Run("maps a rejection to a validation error", func(t *testing.T) {
		srv := newExtractServer(t)
		srv.statuses[firstUUID] = http.StatusUnprocessableEntity
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		_, err := client.extract(ctx, syncwire.ExtractRequest{Session: firstUUID})

		assert.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestRunCyclePushedListWithoutSessions(t *testing.T) {
	t.Run("never pushes the sessions section", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeConfig(t, cfg, extractsConfig(cfg, "[HOME-alpha-project]"))

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		assert.Contains(t, srv.lists, "roots:")
		assert.NotContains(t, srv.lists, "sessions:")
		assert.NotContains(t, srv.lists, alphaKey)
	})

	t.Run("syncs as usual and pushes no extracts key when the config has the old one", func(t *testing.T) {
		cfg, srv := newTestConfig(t, "-home-alice")
		writeConfig(t, cfg, claudeConfig(cfg, "local", defaultIncludes, defaultIncludes)+"extracts:\n  projects: [HOME-alpha-project]\n")
		writeClaudeMD(t, cfg.ClaudeDir, "hello")

		require.NoError(t, New(cfg).RunCycle(context.Background()))

		assert.Equal(t, "hello", srv.pushedContent("global/CLAUDE.md"))
		assert.Contains(t, srv.lists, "roots:")
		assert.NotContains(t, srv.lists, "extracts")
		assert.NotContains(t, srv.lists, "sessions:")
		assert.NotContains(t, srv.lists, alphaKey)
	})
}
