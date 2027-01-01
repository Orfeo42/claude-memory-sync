package syncer

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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

type receivedExtract struct {
	header  syncwire.ExtractHeader
	content []byte
}

type extractServer struct {
	mu          sync.Mutex
	server      *httptest.Server
	batches     [][]receivedExtract
	probes      int
	auth        []string
	probeStatus int
	batchStatus []int
	failSession string
	maxBody     int
	results     map[string][]syncwire.ExtractStatus
	dropped     int
	rawAnswer   string
	answerLimit int
	linePause   time.Duration
	stall       bool
	onRequest   func()
	deadSession string
	down        bool
}

func newExtractServer(t *testing.T) *extractServer {
	t.Helper()
	s := &extractServer{results: map[string][]syncwire.ExtractStatus{}, answerLimit: -1}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+syncwire.PathExtractBatch, func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		parts, err := syncwire.ExtractParts(bytes.NewReader(body), int64(len(body)))
		assert.NoError(t, err)
		if s.onRequest != nil {
			s.onRequest()
		}
		s.down = s.down || slices.ContainsFunc(parts, func(part syncwire.ExtractPart) bool { return part.Header.Session == s.deadSession })
		if s.down && len(parts) == 0 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if len(parts) == 0 {
			s.probes++
			if s.probeStatus != 0 {
				w.WriteHeader(s.probeStatus)
			}
			return
		}
		batch := make([]receivedExtract, len(parts))
		for i, part := range parts {
			batch[i] = receivedExtract{header: part.Header, content: body[part.Offset : part.Offset+part.Header.Size]}
		}
		s.batches = append(s.batches, batch)
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		if s.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if len(s.batchStatus) > 0 {
			status := s.batchStatus[0]
			s.batchStatus = s.batchStatus[1:]
			if status != http.StatusOK {
				w.WriteHeader(status)
				assert.NoError(t, json.NewEncoder(w).Encode(syncwire.Rejection{Code: syncwire.CodeInvalidExtract, Paths: []string{}}))
				return
			}
		}
		if slices.ContainsFunc(batch, func(part receivedExtract) bool { return part.header.Session == s.failSession }) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if s.maxBody > 0 && len(body) > s.maxBody {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if s.rawAnswer != "" {
			_, err := io.WriteString(w, s.rawAnswer)
			assert.NoError(t, err)
			return
		}
		for i, part := range batch {
			if i == s.answerLimit {
				break
			}
			status := syncwire.ExtractStored
			if queued := s.results[part.header.Session]; len(queued) > 0 {
				status, s.results[part.header.Session] = queued[0], queued[1:]
			}
			time.Sleep(s.linePause)
			assert.NoError(t, json.NewEncoder(w).Encode(syncwire.ExtractResult{Index: i, Status: status, Entries: 1, Dropped: s.dropped}))
			assert.NoError(t, http.NewResponseController(w).Flush())
		}
		if s.stall {
			<-r.Context().Done()
		}
	})
	s.server = httptest.NewServer(mux)
	t.Cleanup(s.server.Close)
	return s
}

func (s *extractServer) received() []receivedExtract {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Concat(s.batches...)
}

func (s *extractServer) sessions() []string {
	received := s.received()
	sessions := make([]string, 0, len(received))
	for _, part := range received {
		sessions = append(sessions, part.header.Session)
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

func recordedState(t *testing.T, cfg Config) extractState {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cfg.StateDir, extractStateFile))
	require.NoError(t, err)
	var state extractState
	require.NoError(t, json.Unmarshal(data, &state))
	return state
}

func alphaRecord(t *testing.T, cfg Config, session string) extractRecord {
	t.Helper()
	record, found := recordedState(t, cfg).Logs[keyPrefix+alphaRel(session)]
	require.True(t, found, session)
	return record
}

func prefixSum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func recordedLogs(t *testing.T, cfg Config) []string {
	t.Helper()
	state := recordedState(t, cfg)
	assert.Equal(t, extractStateVersion, state.Version)
	rels := make([]string, 0, len(state.Logs))
	for key := range state.Logs {
		rel, found := strings.CutPrefix(key, keyPrefix)
		assert.True(t, found, key)
		rels = append(rels, rel)
	}
	return rels
}

func assertFailed(t *testing.T, cfg Config, session string) {
	t.Helper()
	record := alphaRecord(t, cfg, session)
	assert.False(t, record.FailedAt.IsZero(), session)
	assert.Zero(t, record.Position, session)
}

func assertSent(t *testing.T, cfg Config, session string) {
	t.Helper()
	record := alphaRecord(t, cfg, session)
	assert.True(t, record.FailedAt.IsZero(), session)
	assert.NotZero(t, record.Position, session)
}

func batchSessions(batches [][]receivedExtract) [][]string {
	all := make([][]string, len(batches))
	for i, batch := range batches {
		for _, part := range batch {
			all[i] = append(all[i], part.header.Session)
		}
	}
	return all
}

func writeThreeLogs(t *testing.T, cfg Config) {
	t.Helper()
	writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
	writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
	writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
}

func confirmedOnDisk(t *testing.T, cfg Config, agent *Agent, step time.Duration) *[]int {
	t.Helper()
	seen := &[]int{}
	clock := time.Now()
	agent.now = func() time.Time {
		data, err := os.ReadFile(filepath.Join(cfg.StateDir, extractStateFile))
		if err == nil {
			var state extractState
			require.NoError(t, json.Unmarshal(data, &state))
			*seen = append(*seen, len(state.Logs))
		}
		clock = clock.Add(step)
		return clock
	}
	return seen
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
		header := srv.received()[0].header
		assert.Equal(t, alphaKey, header.Project)
		assert.Equal(t, "main", header.Log)
		assert.Equal(t, "claude", header.Tool)
		assert.Equal(t, []string{"Bearer " + testToken}, srv.auth)
	})

	t.Run("names a subagent log after its file", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaSlug+"/"+firstUUID+"/subagents/agent-a1_b-2.jsonl", userRecord(t, "hello"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, "agent-a1_b-2", srv.received()[0].header.Log)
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
		assert.Zero(t, srv.probes)

		agent.now = func() time.Time { return time.Now().Add(extractQuietPeriod) }
		require.NoError(t, agent.SendExtracts(ctx))
		assert.Equal(t, []string{firstUUID}, srv.sessions())
	})

	t.Run("sends gzip JSON lines without secrets", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		secret := "ghp_" + "a1B2c3D4e5F6g7H8i9J0" + "k1L2m3N4o5P6q7R8"
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello from alice "+secret), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 1)
		text := sentTexts(t, srv.received()[0].content)
		assert.Contains(t, text, "hello from alice")
		assert.NotContains(t, text, secret)
	})

	t.Run("replaces the agent token found in a log", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "use "+testToken+" now"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 1)
		assert.NotContains(t, sentTexts(t, srv.received()[0].content), testToken)
	})

	t.Run("does not send an unchanged log again", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, New(cfg).SendExtracts(ctx))

		assert.Len(t, srv.sessions(), 1)
		assert.Equal(t, 1, srv.probes)
		assert.Equal(t, []string{alphaMainLog}, recordedLogs(t, cfg))
	})

	t.Run("sends the first upload of several logs in one request, oldest first", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.batches, 1)
		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		header := srv.batches[0][0].header
		assert.Equal(t, int64(0), header.From)
		assert.Equal(t, int64(len(userRecord(t, "first"))), header.To)
		record := alphaRecord(t, cfg, firstUUID)
		assert.Equal(t, header.To, record.Position)
		assert.Equal(t, prefixSum(userRecord(t, "first")), record.Sum)
	})

	t.Run("sends only the new part of a grown log", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "first")
		grown := first + userRecord(t, "second")
		writeExtractLog(t, cfg, alphaMainLog, first, olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, grown, oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		part := srv.received()[1]
		assert.Equal(t, int64(len(first)), part.header.From)
		assert.Equal(t, int64(len(grown)), part.header.To)
		assert.Equal(t, "second", sentTexts(t, part.content))
		assert.Equal(t, prefixSum(grown), alphaRecord(t, cfg, firstUUID).Sum)
	})

	t.Run("sends the whole log when its beginning changed", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "other")+userRecord(t, "second"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		assert.Equal(t, int64(0), srv.received()[1].header.From)
		assert.Equal(t, "other\nsecond", sentTexts(t, srv.received()[1].content))
	})

	t.Run("sends the whole log when it became shorter than the position", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first")+userRecord(t, "second"), olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		assert.Equal(t, int64(0), srv.received()[1].header.From)
		assert.Equal(t, "first", sentTexts(t, srv.received()[1].content))
	})

	t.Run("leaves an incomplete last line for later", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "first")
		second := userRecord(t, "second")
		writeExtractLog(t, cfg, alphaMainLog, first+second[:len(second)-10], olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, first+second, oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		assert.Equal(t, int64(len(first)), srv.received()[0].header.To)
		assert.Equal(t, "first", sentTexts(t, srv.received()[0].content))
		assert.Equal(t, int64(len(first)), srv.received()[1].header.From)
		assert.Equal(t, "second", sentTexts(t, srv.received()[1].content))
	})

	t.Run("finds the last complete line before a very long incomplete one", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "first")
		writeExtractLog(t, cfg, alphaMainLog, first+strings.Repeat("a", 3*lineSearchChunk), oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 1)
		assert.Equal(t, int64(len(first)), srv.received()[0].header.To)
	})

	t.Run("records a log without a complete line and sends nothing", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, `{"type":"user"`, oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Empty(t, srv.sessions())
		assert.Zero(t, alphaRecord(t, cfg, firstUUID).Position)
	})

	t.Run("keeps the position when the new part has no entries", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "first")
		summary := `{"type":"summary"}` + "\n"
		writeExtractLog(t, cfg, alphaMainLog, first, olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaMainLog, first+summary, oldAge+time.Minute)
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.received(), 1)
		record := alphaRecord(t, cfg, firstUUID)
		assert.Equal(t, int64(len(first)), record.Position)
		assert.Equal(t, prefixSum(first), record.Sum)
		assert.Equal(t, int64(len(first+summary)), record.Size)

		writeExtractLog(t, cfg, alphaMainLog, first+summary+userRecord(t, "second"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		assert.Equal(t, int64(len(first)), srv.received()[1].header.From)
		assert.Equal(t, "second", sentTexts(t, srv.received()[1].content))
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
			if srv.probes == 0 {
				assert.NoError(t, os.WriteFile(path, []byte(userRecord(t, "second")+userRecord(t, "more")), 0o600))
			}
		}

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID}, srv.sessions())
		assert.Equal(t, []string{alphaRel(firstUUID)}, recordedLogs(t, cfg))
	})

	t.Run("records a rejected log without a position and warns", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.results[firstUUID] = []syncwire.ExtractStatus{syncwire.ExtractRejected}
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		assert.Zero(t, alphaRecord(t, cfg, firstUUID).Position)
		assert.Empty(t, alphaRecord(t, cfg, firstUUID).Sum)
		assert.NotZero(t, alphaRecord(t, cfg, secondUUID).Position)
		assert.Contains(t, logs.String(), "session extract rejected")
		assert.Contains(t, logs.String(), "session="+firstUUID+" log=main")
		assert.NotContains(t, logs.String(), "msg=first")
	})

	t.Run("records only the failure time when the server refuses the request as too large", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.batchStatus = []int{http.StatusRequestEntityTooLarge}

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Len(t, srv.batches, 1)
		assertFailed(t, cfg, firstUUID)
	})

	t.Run("fails when the server rejects the token", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.probeStatus = http.StatusUnauthorized

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUnauthorized)

		assert.Empty(t, srv.sessions())
	})

	t.Run("goes on after a server error for one log and keeps its state", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.batchLimit = 1
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.batchStatus = []int{http.StatusOK, http.StatusInternalServerError}

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, []string{firstUUID, secondUUID, thirdUUID}, srv.sessions())
		assertSent(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)
		assertSent(t, cfg, thirdUUID)
	})

	t.Run("stores the other logs of a request that fails for one of them", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "second")
		grown := first + userRecord(t, "more")
		writeExtractLog(t, cfg, alphaRel(secondUUID), first, olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		earlier := alphaRecord(t, cfg, secondUUID)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), grown, oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.failSession = secondUUID
		srv.batches = nil
		logs := captureLogs(t)

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, secondUUID, errorAttr(err, "session"))
		assert.Equal(t, alphaKey, errorAttr(err, "project"))
		assert.Equal(t, "main", errorAttr(err, "log"))
		assert.Equal(t, 1, strings.Count(logs.String(), "level=WARN"))
		assert.Contains(t, logs.String(), "sent=2 not_stored=0 dropped_entries=0 waiting=1 requests=4 ")
		assert.Equal(t, [][]string{{firstUUID, secondUUID, thirdUUID}, {firstUUID}, {secondUUID}, {thirdUUID}}, batchSessions(srv.batches))
		assertSent(t, cfg, firstUUID)
		assertSent(t, cfg, thirdUUID)
		failed := alphaRecord(t, cfg, secondUUID)
		assert.False(t, failed.FailedAt.IsZero())
		assert.Equal(t, earlier.Position, failed.Position)
		assert.Equal(t, earlier.Sum, failed.Sum)
		assert.Equal(t, earlier.Size, failed.Size)

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		require.Len(t, srv.batches, 5)
		assert.Equal(t, []string{secondUUID}, batchSessions(srv.batches)[4])
		assert.Equal(t, earlier.Position, srv.batches[4][0].header.From)
	})

	t.Run("drops the failure time of a log once it is stored", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.batchStatus = []int{http.StatusInternalServerError}
		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)
		assertFailed(t, cfg, firstUUID)

		require.NoError(t, agent.SendExtracts(ctx))

		assertSent(t, cfg, firstUUID)
		require.NoError(t, agent.SendExtracts(ctx))
		assert.Len(t, srv.batches, 2)
	})

	t.Run("sends a failed log again although it did not change", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))
		state := recordedState(t, cfg)
		record := state.Logs[keyPrefix+alphaMainLog]
		record.FailedAt = time.Now()
		state.Logs[keyPrefix+alphaMainLog] = record
		require.NoError(t, agent.saveExtractState(state))

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.batches, 1)
		assertSent(t, cfg, firstUUID)
	})

	t.Run("gets the other logs stored past one that takes the server down", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		srv.deadSession = secondUUID

		for range 3 {
			srv.down = false
			require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)
		}

		assertSent(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)
		assertSent(t, cfg, thirdUUID)
	})

	t.Run("has the first confirmation on disk before the request ends", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		seen := confirmedOnDisk(t, cfg, agent, 2*stateSaveInterval)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.batches, 1)
		assert.Contains(t, *seen, 1)
		assert.Contains(t, *seen, 2)
	})

	t.Run("does not write the state again within the save interval", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		seen := confirmedOnDisk(t, cfg, agent, 0)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.batches, 1)
		assert.Contains(t, *seen, 1)
		assert.NotContains(t, *seen, 2)
		assert.Len(t, recordedLogs(t, cfg), 3)
	})

	t.Run("keeps the confirmed log when the request breaks and the server is gone", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		srv.answerLimit = 1
		srv.onRequest = func() {
			if len(srv.batches) == 1 {
				srv.probeStatus = http.StatusServiceUnavailable
			}
		}

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assert.Len(t, srv.batches, 1)
		assertSent(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)
		assertFailed(t, cfg, thirdUUID)
	})

	t.Run("stores everything through lone requests when the server refuses large ones", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		srv.maxBody = 400

		require.NoError(t, agent.SendExtracts(ctx))

		assertSent(t, cfg, firstUUID)
		assertSent(t, cfg, secondUUID)
		assertSent(t, cfg, thirdUUID)
		assert.Equal(t, [][]string{{firstUUID, secondUUID, thirdUUID}, {firstUUID}, {secondUUID}, {thirdUUID}}, batchSessions(srv.batches))
	})

	t.Run("sends nothing more when the server is gone and the failed logs last afterwards", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		srv.batchStatus = []int{http.StatusInternalServerError}
		srv.onRequest = func() {
			if srv.probes > 0 {
				srv.probeStatus = http.StatusServiceUnavailable
			}
		}

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Len(t, srv.batches, 1)
		assert.Equal(t, 2, srv.probes)
		assertFailed(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)

		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.onRequest, srv.probeStatus, srv.batches = nil, 0, nil

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, [][]string{{thirdUUID}, {firstUUID}, {secondUUID}}, batchSessions(srv.batches))
	})

	t.Run("sends the oldest failure first", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		require.NoError(t, agent.saveExtractState(extractState{Version: extractStateVersion, Logs: map[string]extractRecord{
			keyPrefix + alphaRel(firstUUID):  {FailedAt: time.Now()},
			keyPrefix + alphaRel(secondUUID): {FailedAt: time.Now().Add(-time.Hour)},
		}}))

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, [][]string{{secondUUID}, {firstUUID}}, batchSessions(srv.batches))
	})

	t.Run("puts no more parts into a request than the limit", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeThreeLogs(t, cfg)
		agent.api.batchParts = 2

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, [][]string{{firstUUID, secondUUID}, {thirdUUID}}, batchSessions(srv.batches))
	})

	t.Run("sends only the unconfirmed logs again after a broken answer", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.onRequest = func() {
			srv.rawAnswer = ""
			if len(srv.batches) == 0 {
				srv.rawAnswer = `{"index":0,"status":"stored"}` + "\n{\n"
			}
		}

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID, thirdUUID, secondUUID, thirdUUID}, srv.sessions())
		require.Len(t, srv.batches, 3)
		assert.Len(t, recordedLogs(t, cfg), 3)
	})

	t.Run("stops when the context is cancelled", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		cancelled, cancel := context.WithCancel(ctx)
		defer cancel()
		srv.batchStatus = []int{http.StatusInternalServerError}
		srv.onRequest = func() {
			if srv.probes > 0 {
				cancel()
			}
		}

		err := agent.SendExtracts(cancelled)

		require.ErrorIs(t, err, context.Canceled)
		srv.mu.Lock()
		defer srv.mu.Unlock()
		assert.Len(t, srv.batches, 1)
		assert.Equal(t, 1, srv.probes)
	})

	t.Run("cleans nothing for an older server without the endpoint", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		locked := writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		require.NoError(t, os.Chmod(locked, 0o000))
		srv.probeStatus = http.StatusNotFound

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		require.NotErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, 1, srv.probes)
		assert.Empty(t, srv.sessions())
		assert.NoFileExists(t, filepath.Join(cfg.StateDir, extractStateFile))
	})

	t.Run("sends a failed log again in the next cycle", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.results[firstUUID] = []syncwire.ExtractStatus{syncwire.ExtractFailed}
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{alphaRel(secondUUID)}, recordedLogs(t, cfg))
		assert.Contains(t, logs.String(), "failed to store a session extract")

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{firstUUID, secondUUID, firstUUID}, srv.sessions())
		assert.ElementsMatch(t, []string{alphaRel(firstUUID), alphaRel(secondUUID)}, recordedLogs(t, cfg))
	})

	t.Run("sends a moved log as a whole in the next cycle", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		first := userRecord(t, "first")
		writeExtractLog(t, cfg, alphaRel(firstUUID), first, olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaRel(firstUUID), first+userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "third"), oldAge)
		srv.results[firstUUID] = []syncwire.ExtractStatus{syncwire.ExtractMoved}
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.batches, 2)
		assert.Equal(t, int64(len(first)), srv.batches[1][0].header.From)
		assert.Equal(t, []string{alphaRel(secondUUID)}, recordedLogs(t, cfg))
		assert.Contains(t, logs.String(), "ends elsewhere")
		require.NoError(t, agent.SendExtracts(ctx))
		require.Len(t, srv.batches, 3)
		require.Len(t, srv.batches[2], 1)
		assert.Equal(t, int64(0), srv.batches[2][0].header.From)
		assert.Equal(t, "first\nsecond", sentTexts(t, srv.batches[2][0].content))
		assert.Equal(t, srv.batches[2][0].header.To, alphaRecord(t, cfg, firstUUID).Position)
	})

	t.Run("remembers a moved log when the call ends early", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.answerIdle = time.Second
		first := userRecord(t, "first")
		writeExtractLog(t, cfg, alphaRel(firstUUID), first, olderAge)
		require.NoError(t, agent.SendExtracts(ctx))
		writeExtractLog(t, cfg, alphaRel(firstUUID), first+userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "third"), oldAge)
		srv.results[firstUUID] = []syncwire.ExtractStatus{syncwire.ExtractMoved}
		srv.answerLimit = 1
		srv.stall = true

		require.ErrorIs(t, agent.SendExtracts(ctx), context.DeadlineExceeded)

		assertFailed(t, cfg, secondUUID)
		require.ErrorIs(t, agent.SendExtracts(ctx), context.DeadlineExceeded)
		received := srv.received()
		assert.Equal(t, firstUUID, received[3].header.Session)
		assert.Equal(t, int64(0), received[3].header.From)
		assertSent(t, cfg, firstUUID)
	})

	t.Run("records an ignored log as sent", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "hello"), oldAge)
		srv.results[firstUUID] = []syncwire.ExtractStatus{syncwire.ExtractIgnored}
		srv.dropped = 3
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.NotZero(t, alphaRecord(t, cfg, firstUUID).Position)
		assert.Contains(t, logs.String(), "sent=1 not_stored=1 dropped_entries=3 waiting=0 requests=1 bytes="+strconv.Itoa(len(srv.received()[0].content))+" clean_ms=")
		assert.Contains(t, logs.String(), "send_ms=")
	})

	t.Run("keeps what a short answer confirmed and sends the rest alone", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.answerLimit = 1
		srv.onRequest = func() {
			if len(srv.batches) == 1 {
				srv.answerLimit = 0
			}
		}

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, [][]string{{firstUUID, secondUUID}, {secondUUID}}, batchSessions(srv.batches))
		assertSent(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)
	})

	t.Run("goes on with the next request after a short answer", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.batchLimit = 1
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.answerLimit = 0

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assert.Len(t, srv.batches, 2)
	})

	t.Run("fails on an unreadable answer line", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.rawAnswer = "{\n"

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assertFailed(t, cfg, firstUUID)
	})

	t.Run("fails on an index out of range", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.rawAnswer = `{"index":1,"status":"stored"}` + "\n"

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assertFailed(t, cfg, firstUUID)
	})

	t.Run("keeps the first answer of a repeated index and sends the rest alone", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.rawAnswer = `{"index":0,"status":"stored"}` + "\n" + `{"index":0,"status":"stored"}` + "\n"
		srv.onRequest = func() {
			if len(srv.batches) == 1 {
				srv.rawAnswer = ""
			}
		}

		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, [][]string{{firstUUID, secondUUID}, {secondUUID}}, batchSessions(srv.batches))
		assertSent(t, cfg, firstUUID)
		assertSent(t, cfg, secondUUID)
		assert.Contains(t, logs.String(), "request with several session extracts failed, sending the unanswered ones alone")
	})

	t.Run("fails on an unknown status", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaMainLog, userRecord(t, "first"), oldAge)
		srv.rawAnswer = `{"index":0,"status":"kept"}` + "\n"

		require.ErrorIs(t, agent.SendExtracts(ctx), domain.ErrUpstream)

		assertFailed(t, cfg, firstUUID)
	})

	t.Run("gives up when no further answer line arrives", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.answerIdle = time.Second
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		srv.answerLimit = 1
		srv.stall = true

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, domain.ErrUpstream)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, []string{firstUUID, secondUUID}, srv.sessions())
		assertSent(t, cfg, firstUUID)
		assertFailed(t, cfg, secondUUID)
	})

	t.Run("sends nothing more after a log that is never answered", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.answerIdle = time.Second
		writeThreeLogs(t, cfg)
		require.NoError(t, agent.saveExtractState(extractState{Version: extractStateVersion, Logs: map[string]extractRecord{
			keyPrefix + alphaRel(firstUUID):  {FailedAt: time.Now().Add(-3 * time.Hour)},
			keyPrefix + alphaRel(secondUUID): {FailedAt: time.Now().Add(-2 * time.Hour)},
			keyPrefix + alphaRel(thirdUUID):  {FailedAt: time.Now().Add(-time.Hour)},
		}}))
		srv.answerLimit = 0
		srv.stall = true

		err := agent.SendExtracts(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, firstUUID, errorAttr(err, "session"))
		assert.Equal(t, []string{firstUUID}, srv.sessions())
		srv.mu.Lock()
		srv.answerLimit = -1
		srv.stall = false
		srv.mu.Unlock()
		require.NoError(t, agent.SendExtracts(ctx))
		assert.Equal(t, []string{firstUUID, secondUUID, thirdUUID, firstUUID}, srv.sessions())
	})

	t.Run("goes on while answer lines keep arriving", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		agent.api.answerIdle = time.Second
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		srv.linePause = 450 * time.Millisecond

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, recordedLogs(t, cfg), 3)
	})

	t.Run("splits what is above the batch size into several requests", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge+time.Minute)
		writeExtractLog(t, cfg, alphaRel(thirdUUID), userRecord(t, "third"), oldAge)
		agent.api.batchLimit = 600
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.batches, 2)
		assert.Len(t, srv.batches[0], 2)
		assert.Len(t, srv.batches[1], 1)
		assert.Equal(t, []string{firstUUID, secondUUID, thirdUUID}, srv.sessions())
		assert.Contains(t, logs.String(), "requests=2")
	})

	t.Run("sends a log above the batch size on its own", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		agent.api.batchLimit = 1

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Len(t, srv.batches, 2)
		assert.Len(t, recordedLogs(t, cfg), 2)
	})

	t.Run("reads records without a position", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		path := writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first"), olderAge)
		writeExtractLog(t, cfg, alphaRel(secondUUID), userRecord(t, "second"), oldAge)
		info, err := os.Stat(path)
		require.NoError(t, err)
		stamp, err := info.ModTime().MarshalText()
		require.NoError(t, err)
		old := `{"version":3,"logs":{"` + keyPrefix + alphaRel(firstUUID) + `":{"size":` + strconv.FormatInt(info.Size(), 10) + `,"mod_time":"` + string(stamp) + `"},"` +
			keyPrefix + alphaRel(secondUUID) + `":{"size":0,"mod_time":"0001-01-01T00:00:00Z","failed_at":"2026-01-02T03:04:05Z"}}}`
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), []byte(old), 0o600))
		logs := captureLogs(t)

		require.NoError(t, agent.SendExtracts(ctx))

		assert.Equal(t, []string{secondUUID}, srv.sessions())
		assert.Equal(t, int64(0), srv.received()[0].header.From)
		assert.NotContains(t, logs.String(), "extract state is")

		writeExtractLog(t, cfg, alphaRel(firstUUID), userRecord(t, "first")+userRecord(t, "more"), oldAge)
		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 2)
		assert.Equal(t, int64(0), srv.received()[1].header.From)
		assert.Equal(t, "first\nmore", sentTexts(t, srv.received()[1].content))
	})

	t.Run("reports the entries the agent left out", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		call := `{"type":"assistant","uuid":"a1","timestamp":"2026-01-02T03:04:05Z","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"printenv"}}]}}`
		output := `{"type":"user","uuid":"u1","timestamp":"2026-01-02T03:04:06Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ALICE=1"}]}}`
		writeExtractLog(t, cfg, alphaMainLog, call+"\n"+output+"\n", oldAge)

		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 1)
		assert.Equal(t, 1, srv.received()[0].header.Dropped)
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

	t.Run("sends every session complete again on a state of version 2", func(t *testing.T) {
		agent, cfg, srv := newExtractAgent(t, `["*"]`)
		long := strings.Repeat("a", 5000)
		path := writeExtractLog(t, cfg, alphaMainLog, userRecord(t, long), oldAge)
		info, err := os.Stat(path)
		require.NoError(t, err)
		old, err := json.Marshal(extractState{Version: 2, Logs: map[string]extractRecord{keyPrefix + alphaMainLog: {Size: info.Size(), ModTime: info.ModTime(), Position: info.Size(), Sum: "sent before"}}})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), old, 0o600))

		require.NoError(t, agent.SendExtracts(ctx))
		require.NoError(t, agent.SendExtracts(ctx))

		require.Len(t, srv.received(), 1)
		assert.Equal(t, int64(0), srv.received()[0].header.From)
		assert.Equal(t, long, sentTexts(t, srv.received()[0].content))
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
		require.NoError(t, os.WriteFile(filepath.Join(cfg.StateDir, extractStateFile), []byte(`{"version":4,"logs":{}}`), 0o600))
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

func collectAnswers(ctx context.Context, client *apiClient, parts []extractPart) ([]syncwire.ExtractResult, error) {
	answers, err := client.extractBatch(ctx, parts)
	if err != nil {
		return nil, err
	}
	defer answers.close()
	var results []syncwire.ExtractResult
	for answers.next() {
		results = append(results, answers.result)
	}
	return results, answers.failure
}

func TestAPIClientExtractBatch(t *testing.T) {
	ctx := context.Background()
	part := extractPart{header: syncwire.ExtractHeader{Session: firstUUID}, content: []byte("content")}

	t.Run("streams the parts and returns the results", func(t *testing.T) {
		srv := newExtractServer(t)
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		got, err := collectAnswers(ctx, client, []extractPart{part})

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, syncwire.ExtractStored, got[0].Status)
		require.Len(t, srv.received(), 1)
		assert.Equal(t, []byte("content"), srv.received()[0].content)
		assert.Equal(t, []string{"Bearer " + testToken}, srv.auth)
	})

	t.Run("stops at more answers than parts", func(t *testing.T) {
		srv := newExtractServer(t)
		srv.rawAnswer = `{"index":0,"status":"stored"}` + "\n" + `{"index":1,"status":"stored"}` + "\n"
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		got, err := collectAnswers(ctx, client, []extractPart{part})

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Len(t, got, 1)
	})

	t.Run("maps a rejection to a validation error", func(t *testing.T) {
		srv := newExtractServer(t)
		srv.batchStatus = []int{http.StatusUnprocessableEntity}
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		_, err := collectAnswers(ctx, client, []extractPart{part})

		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("reports a server that is away", func(t *testing.T) {
		srv := newExtractServer(t)
		srv.server.Close()
		client := newAPIClient(Config{ServerURL: srv.server.URL, Token: testToken})

		_, err := collectAnswers(ctx, client, []extractPart{part})

		assert.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("has no total time limit", func(t *testing.T) {
		client := newAPIClient(Config{})

		assert.Zero(t, client.stream.Timeout)
		assert.Same(t, client.http.Transport, client.stream.Transport)
		assert.Equal(t, answerIdleTimeout, client.answerIdle)
		assert.Equal(t, syncwire.MaxExtractBatchSize, client.batchLimit)
		assert.Equal(t, syncwire.MaxExtractBatchParts, client.batchParts)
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
