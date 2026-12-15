package syncer

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
)

const (
	testToken  = "test-token"
	versionLen = 40
)

type recordedRequest struct {
	method   string
	path     string
	rawQuery string
	auth     string
}

type fakeServer struct {
	t      *testing.T
	server *httptest.Server

	mu             sync.Mutex
	blobs          map[string][]byte
	pushed         map[string]string
	marker         map[string]string
	canonical      map[string][]byte
	canonicalLists string
	commits        int
	lists          string
	usage          string
	deletions      string
	pushes         int
	lastChanged    []string
	requests       []recordedRequest
	pushRequests   []syncwire.PushRequest
	fileRequests   [][]string
	wrongContent   map[string][]byte
	rejection      *syncwire.Rejection
	forcedStatus   int
	alwaysMissing  bool
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{
		t:            t,
		blobs:        map[string][]byte{},
		pushed:       map[string]string{},
		canonical:    map[string][]byte{},
		wrongContent: map[string][]byte{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+syncwire.PathPush, f.handlePush)
	mux.HandleFunc("GET "+syncwire.PathManifest, f.handleManifest)
	mux.HandleFunc("POST "+syncwire.PathFiles, f.handleFiles)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeServer) begin(w http.ResponseWriter, r *http.Request) bool {
	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{method: r.Method, path: r.URL.Path, rawQuery: r.URL.RawQuery, auth: r.Header.Get("Authorization")})
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	if f.forcedStatus != 0 {
		w.WriteHeader(f.forcedStatus)
		return false
	}
	return true
}

func (f *fakeServer) write(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err := w.Write(body)
	assert.NoError(f.t, err)
}

func (f *fakeServer) reject(w http.ResponseWriter, status int, rejection syncwire.Rejection) {
	body, err := json.Marshal(rejection.Normalize())
	require.NoError(f.t, err)
	f.write(w, status, body)
}

func (f *fakeServer) handlePush(w http.ResponseWriter, r *http.Request) {
	ok := f.begin(w, r)
	defer f.mu.Unlock()
	if !ok {
		return
	}

	var req syncwire.PushRequest
	assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&req))
	f.pushRequests = append(f.pushRequests, req)
	if f.rejection != nil {
		f.reject(w, http.StatusUnprocessableEntity, *f.rejection)
		return
	}
	if err := req.Validate(); err != nil {
		f.reject(w, http.StatusUnprocessableEntity, syncwire.Rejection{Code: syncwire.CodeHashMismatch})
		return
	}

	missing := []string{}
	for _, file := range req.Files {
		if _, held := f.blobs[file.SHA256]; f.alwaysMissing || (file.Content == nil && !held) {
			missing = append(missing, file.Path)
		}
	}
	if len(missing) > 0 {
		f.reject(w, http.StatusConflict, syncwire.Rejection{Code: syncwire.CodeMissingContent, Paths: missing})
		return
	}

	next := map[string]string{}
	for _, file := range req.Files {
		if file.Content != nil {
			f.blobs[file.SHA256] = *file.Content
		}
		next[file.Path] = file.SHA256
	}
	f.lastChanged = changedPaths(f.pushed, next)
	f.pushed = next
	f.lists = req.Lists
	f.usage = req.Usage
	f.deletions = req.Deletions
	f.pushes++
	body, err := json.Marshal(syncwire.PushResponse{Commit: "c", Changed: len(f.lastChanged)})
	assert.NoError(f.t, err)
	f.write(w, http.StatusOK, body)
}

func changedPaths(before, after map[string]string) []string {
	changed := []string{}
	for path, sum := range after {
		if before[path] != sum {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changed = append(changed, path)
		}
	}
	slices.Sort(changed)
	return changed
}

func (f *fakeServer) canonicalVersion() string {
	if f.commits == 0 {
		return ""
	}
	var listing strings.Builder
	listing.WriteString(strconv.Itoa(f.commits) + "\x00")
	for _, path := range slices.Sorted(maps.Keys(f.canonical)) {
		listing.WriteString(path + "\x00" + syncwire.Sum(f.canonical[path]) + "\x00")
	}
	return syncwire.Sum([]byte(listing.String()))[:versionLen]
}

func (f *fakeServer) handleManifest(w http.ResponseWriter, r *http.Request) {
	ok := f.begin(w, r)
	defer f.mu.Unlock()
	if !ok {
		return
	}

	resp := syncwire.ManifestResponse{Version: f.canonicalVersion(), Lists: f.canonicalLists, Files: []syncwire.Entry{}, Pending: []string{}}
	for _, path := range slices.Sorted(maps.Keys(f.canonical)) {
		resp.Files = append(resp.Files, syncwire.Entry{Path: path, SHA256: syncwire.Sum(f.canonical[path]), Size: int64(len(f.canonical[path]))})
	}
	if f.marker != nil {
		resp.Processed = true
		resp.Pending = changedPaths(f.marker, f.pushed)
	}
	body, err := json.Marshal(resp)
	assert.NoError(f.t, err)
	f.write(w, http.StatusOK, body)
}

func (f *fakeServer) handleFiles(w http.ResponseWriter, r *http.Request) {
	ok := f.begin(w, r)
	defer f.mu.Unlock()
	if !ok {
		return
	}

	var req syncwire.FilesRequest
	assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&req))
	f.fileRequests = append(f.fileRequests, req.Paths)
	if err := req.Validate(); err != nil || req.Version != f.canonicalVersion() {
		f.reject(w, http.StatusUnprocessableEntity, syncwire.Rejection{Code: syncwire.CodeUnknownVersion})
		return
	}

	resp := syncwire.FilesResponse{Files: []syncwire.File{}}
	for _, path := range req.Paths {
		content, held := f.canonical[path]
		if !held {
			f.reject(w, http.StatusUnprocessableEntity, syncwire.Rejection{Code: syncwire.CodeInvalidPath, Paths: []string{path}})
			return
		}
		sum := syncwire.Sum(content)
		if wrong, ok := f.wrongContent[path]; ok {
			content = wrong
		}
		resp.Files = append(resp.Files, syncwire.File{Path: path, SHA256: sum, Content: &content})
	}
	body, err := json.Marshal(resp)
	assert.NoError(f.t, err)
	f.write(w, http.StatusOK, body)
}

func (f *fakeServer) seed(path, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canonical[path] = []byte(content)
	f.commits++
}

func (f *fakeServer) seedLists(content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canonicalLists = content
}

func (f *fakeServer) remove(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.canonical, path)
	f.commits++
}

func (f *fakeServer) advanceMarker() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marker = maps.Clone(f.pushed)
}

func (f *fakeServer) forgetContent() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blobs = map[string][]byte{}
}

func (f *fakeServer) pushedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.pushed))
}

func (f *fakeServer) pushedContent(path string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	sum, ok := f.pushed[path]
	require.True(f.t, ok, path)
	return string(f.blobs[sum])
}

func (f *fakeServer) pushCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pushes
}

func (f *fakeServer) recorded() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

func (f *fakeServer) pushRequestLog() []syncwire.PushRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pushRequests)
}

func (f *fakeServer) downloaded() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.fileRequests)
}

func (f *fakeServer) deletionPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	file, err := deletions.Parse([]byte(f.deletions))
	require.NoError(f.t, err)
	paths := make([]string, 0, len(file.Deleted))
	for _, record := range file.Deleted {
		paths = append(paths, record.Path)
	}
	return paths
}

func (f *fakeServer) lastChange() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lastChanged)
}

func claudeClient(claudeDir string) synclist.Client {
	client := synclist.DefaultClient()
	root := client.Roots[synclist.DefaultRootName]
	root.Path = claudeDir
	client.Roots[synclist.DefaultRootName] = root
	return client
}

func newRootSet(t *testing.T, client synclist.Client, slugPrefix string) rootSet {
	t.Helper()
	roots, err := resolveRoots(client, slugPrefix)
	require.NoError(t, err)
	return roots
}

func newTestConfig(t *testing.T, slugPrefix string) (Config, *fakeServer) {
	t.Helper()
	srv := newFakeServer(t)
	cfg := Config{
		ServerURL:  srv.server.URL,
		Token:      testToken,
		SlugPrefix: slugPrefix,
		ClaudeDir:  t.TempDir(),
		StateDir:   t.TempDir(),
		ConfigPath: filepath.Join(t.TempDir(), "claude-memory-agent", "config.yaml"),
	}
	return cfg, srv
}

func writeClaudeMD(t *testing.T, claudeDir, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(claudeDir, "CLAUDE.md"), []byte(content), 0o644))
}

func (f *fakeServer) setStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forcedStatus = status
}

func (f *fakeServer) setAlwaysMissing(value bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alwaysMissing = value
}

func (f *fakeServer) setRejection(rejection *syncwire.Rejection) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rejection = rejection
}

func (f *fakeServer) setWrongContent(path, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wrongContent[path] = []byte(content)
}
