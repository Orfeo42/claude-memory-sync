package syncapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strings"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/hiddentext"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
	"claude-memory-sync/internal/usage"
)

const (
	manifestFileName = "manifest.json"
	manifestVersion  = 1
	maxListsSize     = 64 << 10
	commitMessage    = "sync: %d paths changed"
)

type storedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type storedManifest struct {
	Version int          `json:"version"`
	Files   []storedFile `json:"files"`
}

type headState struct {
	blobs  map[string]string
	hashes map[string]string
}

type rootFile struct {
	path    string
	content []byte
}

func (h *Handler) push(ctx context.Context, w http.ResponseWriter, r *http.Request, machine machines.Machine) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, syncwire.MaxRequestSize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req syncwire.PushRequest
	if err := decoder.Decode(&req); err != nil {
		return nil, decodeError(err)
	}

	if err := validatePush(req); err != nil {
		return nil, err
	}

	var resp syncwire.PushResponse
	lockPath := gitserver.ClientLockPath(h.reposRoot, machine.Name)
	err := gitutil.WithFileLock(lockPath, func() error {
		var pushErr error
		resp, pushErr = h.commitPush(ctx, machine.Name, req)
		return pushErr
	})
	if err != nil {
		return nil, err
	}

	return json.Marshal(resp)
}

func validatePush(req syncwire.PushRequest) error {
	if err := req.Validate(); err != nil {
		return validationRejection(err)
	}

	if len(req.Lists) > maxListsSize {
		return reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidLists, []string{synclist.FileName})
	}
	if _, err := synclist.ParseClient([]byte(req.Lists)); err != nil {
		return reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidLists, []string{synclist.FileName})
	}

	if req.Deletions != "" {
		if _, err := deletions.Parse([]byte(req.Deletions)); err != nil {
			return reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidDeletions, []string{deletions.FileName})
		}
	}

	if req.Usage != "" {
		_, err := usage.Parse([]byte(req.Usage))
		if err != nil || len(req.Usage) > syncwire.MaxFileSize {
			return reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidUsage, []string{usage.FileName})
		}
	}

	return nil
}

func rootFiles(req syncwire.PushRequest) []rootFile {
	files := []rootFile{{path: synclist.FileName, content: []byte(req.Lists)}}
	if req.Usage != "" {
		files = append(files, rootFile{path: usage.FileName, content: []byte(req.Usage)})
	}
	if req.Deletions != "" {
		files = append(files, rootFile{path: deletions.FileName, content: []byte(req.Deletions)})
	}

	return files
}

func loadHead(ctx context.Context, dir, head string) (headState, error) {
	state := headState{blobs: map[string]string{}, hashes: map[string]string{}}
	if head == "" {
		return state, nil
	}

	blobs, err := listTree(ctx, dir, head)
	if err != nil {
		return headState{}, err
	}
	state.blobs = blobs

	manifestBlob, found := blobs[manifestFileName]
	if !found {
		return state, nil
	}

	content, err := readBlob(ctx, dir, manifestBlob)
	if err != nil {
		return headState{}, err
	}

	var stored storedManifest
	if err := json.Unmarshal(content, &stored); err != nil {
		return headState{}, domain.Error(domain.ErrInternal, "stored manifest is corrupt", slog.String("commit", head))
	}
	for _, file := range stored.Files {
		state.hashes[file.Path] = file.SHA256
	}

	return state, nil
}

func (s headState) holds(file syncwire.File) bool {
	_, present := s.blobs[file.Path]
	return present && s.hashes[file.Path] == file.SHA256
}

func contentRejection(req syncwire.PushRequest, state headState) error {
	var secrets, hidden []string
	check := func(path string, content []byte) {
		if githook.ContainsSecret(content) {
			secrets = append(secrets, path)
			return
		}
		if _, found := hiddentext.Find(content); found {
			hidden = append(hidden, path)
		}
	}

	for _, file := range rootFiles(req) {
		check(file.path, file.content)
	}
	for _, file := range req.Files {
		if file.Content != nil && !state.holds(file) {
			check(file.Path, *file.Content)
		}
	}

	if len(secrets) > 0 {
		slices.Sort(secrets)
		return reject(http.StatusUnprocessableEntity, syncwire.CodeSecretDetected, secrets)
	}
	if len(hidden) > 0 {
		slices.Sort(hidden)
		return reject(http.StatusUnprocessableEntity, syncwire.CodeHiddenText, hidden)
	}

	return nil
}

func checkContent(req syncwire.PushRequest, state headState) error {
	if err := contentRejection(req, state); err != nil {
		return err
	}

	return missingContent(req, state)
}

func missingContent(req syncwire.PushRequest, state headState) error {
	var missing []string
	for _, file := range req.Files {
		if file.Content == nil && !state.holds(file) {
			missing = append(missing, file.Path)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	slices.Sort(missing)
	return reject(http.StatusConflict, syncwire.CodeMissingContent, missing)
}

func (h *Handler) commitPush(ctx context.Context, name string, req syncwire.PushRequest) (syncwire.PushResponse, error) {
	dir := gitserver.ClientDir(h.reposRoot, name)

	exists, err := gitserver.RepoExists(dir)
	if err != nil {
		return syncwire.PushResponse{}, err
	}

	head := ""
	if exists {
		head = revision(ctx, dir, mainRef)
	}

	state, err := loadHead(ctx, dir, head)
	if err != nil {
		return syncwire.PushResponse{}, err
	}

	if err := checkContent(req, state); err != nil {
		return syncwire.PushResponse{}, err
	}

	if _, err := gitserver.EnsureClient(ctx, h.reposRoot, name); err != nil {
		return syncwire.PushResponse{}, err
	}

	tree, err := buildTree(ctx, dir, req, state)
	if err != nil {
		return syncwire.PushResponse{}, err
	}

	return commitIfChanged(ctx, dir, name, head, tree)
}

func commitIfChanged(ctx context.Context, dir, name, head, tree string) (syncwire.PushResponse, error) {
	headTree := ""
	if head != "" {
		headTree = revision(ctx, dir, head+"^{tree}")
	}
	if tree == headTree {
		return syncwire.PushResponse{Commit: head}, nil
	}

	base := headTree
	if base == "" {
		base = emptyTreeSHA
	}
	paths, err := changedPaths(ctx, dir, base, tree)
	if err != nil {
		return syncwire.PushResponse{}, err
	}

	changed := 0
	for _, path := range paths {
		if strings.Contains(path, "/") {
			changed++
		}
	}

	commit, err := commitTree(ctx, dir, name, tree, head, fmt.Sprintf(commitMessage, changed))
	if err != nil {
		return syncwire.PushResponse{}, err
	}

	return syncwire.PushResponse{Commit: commit, Changed: changed}, nil
}

func buildTree(ctx context.Context, dir string, req syncwire.PushRequest, state headState) (string, error) {
	root := &treeNode{children: map[string]*treeNode{}}
	stored := storedManifest{Version: manifestVersion, Files: make([]storedFile, 0, len(req.Files))}

	for _, file := range req.Files {
		blob := state.blobs[file.Path]
		if file.Content != nil {
			written, err := writeBlob(ctx, dir, *file.Content)
			if err != nil {
				return "", err
			}
			blob = written
		}

		if !root.insert(file.Path, blob) {
			return "", reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidPath, []string{file.Path})
		}
		stored.Files = append(stored.Files, storedFile{Path: file.Path, SHA256: file.SHA256})
	}

	sort.Slice(stored.Files, func(i, j int) bool { return stored.Files[i].Path < stored.Files[j].Path })
	manifest, err := json.Marshal(stored)
	if err != nil {
		return "", domain.Error(domain.ErrInternal, "failed to encode manifest")
	}

	extra := append(rootFiles(req), rootFile{path: manifestFileName, content: manifest})
	for _, file := range extra {
		blob, err := writeBlob(ctx, dir, file.content)
		if err != nil {
			return "", err
		}
		if !root.insert(file.path, blob) {
			return "", reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidPath, []string{file.path})
		}
	}

	return writeTree(ctx, dir, root)
}
