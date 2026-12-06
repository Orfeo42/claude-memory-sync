package knowgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

type snapshot struct {
	Version   int                  `json:"version"`
	BuiltFrom string               `json:"built_from"`
	Files     map[string]fileFacts `json:"files"`
}

type treeEntry struct {
	oid  string
	size int
}

func headSHA(ctx context.Context, workDir string) (string, error) {
	info, err := os.Stat(workDir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", domain.Error(domain.ErrNotFound, "work dir not found", slog.String("work_dir", workDir))
	}
	if err != nil {
		return "", domain.Error(err, "stat work dir", slog.String("work_dir", workDir))
	}
	if !info.IsDir() {
		return "", domain.Error(domain.ErrNotFound, "work dir is not a directory", slog.String("work_dir", workDir))
	}

	head, err := gitutil.RunOutput(ctx, workDir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", domain.Error(domain.ErrNotFound, "work repo has no HEAD", slog.String("work_dir", workDir), slog.String("cause", err.Error()))
	}
	return head, nil
}

func loadSnapshot(file string) (snapshot, bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return snapshot{}, false
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil || snap.Version != FormatVersion || snap.Files == nil {
		return snapshot{}, false
	}
	return snap, true
}

func saveSnapshot(file string, snap snapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return domain.Error(err, "encode graph snapshot")
	}

	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return domain.Error(err, "create graph snapshot dir", slog.String("dir", dir))
	}
	tmp, err := os.CreateTemp(dir, ".knowgraph-*.tmp")
	if err != nil {
		return domain.Error(err, "create graph snapshot temp file", slog.String("dir", dir))
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "write graph snapshot temp file", slog.String("file", tmp.Name()))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "close graph snapshot temp file", slog.String("file", tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		_ = os.Remove(tmp.Name())
		return domain.Error(err, "replace graph snapshot", slog.String("file", file))
	}
	return nil
}

func listTree(ctx context.Context, workDir, head string) (map[string]treeEntry, error) {
	out, err := gitutil.RunInput(ctx, workDir, nil, "ls-tree", "-r", "-z", "--format=%(objectname) %(objectsize) %(path)", head)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	entries := map[string]treeEntry{}
	for record := range bytes.SplitSeq(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		oid, rest, okOid := strings.Cut(string(record), " ")
		rawSize, filePath, okSize := strings.Cut(rest, " ")
		if !okOid || !okSize {
			return nil, domain.Error(domain.ErrInternal, "unexpected ls-tree record", slog.String("record", string(record)))
		}
		size, err := strconv.Atoi(rawSize)
		if err != nil {
			continue
		}
		entries[filePath] = treeEntry{oid: oid, size: size}
	}
	return entries, nil
}

func readBlobs(ctx context.Context, workDir string, names []string) ([][]byte, error) {
	if len(names) == 0 {
		return nil, nil
	}

	stdin := []byte(strings.Join(names, "\n") + "\n")
	out, err := gitutil.RunInput(ctx, workDir, stdin, "cat-file", "--batch")
	if err != nil {
		return nil, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	blobs := make([][]byte, 0, len(names))
	pos := 0
	for _, name := range names {
		newline := bytes.IndexByte(out[pos:], '\n')
		if newline < 0 {
			return nil, domain.Error(domain.ErrInternal, "truncated cat-file output", slog.String("object", name))
		}
		fields := strings.Fields(string(out[pos : pos+newline]))
		if len(fields) != 3 || fields[1] != "blob" {
			return nil, domain.Error(domain.ErrNotFound, "git object not readable", slog.String("object", name))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, domain.Error(domain.ErrInternal, "invalid cat-file size", slog.String("object", name))
		}
		start := pos + newline + 1
		if start+size > len(out) {
			return nil, domain.Error(domain.ErrInternal, "truncated cat-file content", slog.String("object", name))
		}
		blobs = append(blobs, out[start:start+size])
		pos = start + size + 1
	}
	return blobs, nil
}

func lastCommits(ctx context.Context, workDir, rev string) (map[string]int64, error) {
	out, err := gitutil.RunInput(ctx, workDir, nil, "log", "-z", "--format=%x01%ct", "--name-only", rev)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	times := map[string]int64{}
	var stamp int64
	afterHeader := false
	for token := range bytes.SplitSeq(out, []byte{0}) {
		if len(token) > 0 && token[0] == 1 {
			stamp, err = strconv.ParseInt(string(token[1:]), 10, 64)
			if err != nil {
				return nil, domain.Error(domain.ErrInternal, "invalid commit time", slog.String("value", string(token[1:])))
			}
			afterHeader = true
			continue
		}
		filePath := string(token)
		if afterHeader {
			filePath = strings.TrimPrefix(filePath, "\n")
			afterHeader = false
		}
		loc, ok := classify(filePath)
		if !ok {
			continue
		}
		if _, seen := times[loc.id]; !seen {
			times[loc.id] = stamp
		}
	}
	return times, nil
}

func changedPaths(ctx context.Context, workDir, from, to string) ([]string, error) {
	out, err := gitutil.RunInput(ctx, workDir, nil, "diff", "--name-status", "--no-renames", "-z", from, to)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	tokens := bytes.Split(bytes.TrimRight(out, "\x00"), []byte{0})
	var paths []string
	for i := 1; i < len(tokens); i += 2 {
		paths = append(paths, string(tokens[i]))
	}
	return paths, nil
}

func skillSizes(entries map[string]treeEntry) map[string]int {
	sizes := map[string]int{}
	for filePath, entry := range entries {
		if loc, ok := classify(filePath); ok && loc.kind == KindSkill {
			sizes[loc.id] += entry.size
		}
	}
	return sizes
}

func touchedLocations(ctx context.Context, workDir, head, from string, entries map[string]treeEntry) (map[string]location, error) {
	paths := slices.Collect(maps.Keys(entries))
	if from != "" {
		var err error
		paths, err = changedPaths(ctx, workDir, from, head)
		if err != nil {
			return nil, err
		}
	}

	touched := map[string]location{}
	for _, filePath := range paths {
		if loc, ok := classify(filePath); ok {
			touched[loc.id] = loc
		}
	}
	return touched, nil
}

func rebuild(ctx context.Context, workDir, head, from string, base snapshot) (snapshot, error) {
	entries, err := listTree(ctx, workDir, head)
	if err != nil {
		return snapshot{}, err
	}

	touched, err := touchedLocations(ctx, workDir, head, from, entries)
	if err != nil {
		return snapshot{}, err
	}
	rev := head
	if from != "" {
		rev = from + ".." + head
	}

	var readIDs, oids []string
	for _, id := range slices.Sorted(maps.Keys(touched)) {
		entry, present := entries[id]
		if !present {
			delete(base.Files, id)
			continue
		}
		readIDs = append(readIDs, id)
		oids = append(oids, entry.oid)
	}

	blobs, err := readBlobs(ctx, workDir, oids)
	if err != nil {
		return snapshot{}, err
	}
	times, err := lastCommits(ctx, workDir, rev)
	if err != nil {
		return snapshot{}, err
	}

	sizes := skillSizes(entries)
	for i, id := range readIDs {
		facts := extract(touched[id], blobs[i], sizes[id])
		facts.LastCommit = base.Files[id].LastCommit
		if stamp, ok := times[id]; ok {
			facts.LastCommit = stamp
		}
		base.Files[id] = facts
	}

	base.Version = FormatVersion
	base.BuiltFrom = head
	return base, nil
}

func (s *Store) current(ctx context.Context) (snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	head, err := headSHA(ctx, s.workDir)
	if err != nil {
		return snapshot{}, err
	}

	snap, ok := loadSnapshot(s.file)
	if ok && snap.BuiltFrom == head {
		return snap, nil
	}

	from := ""
	if ok {
		ancestor, err := gitutil.IsAncestor(ctx, s.workDir, snap.BuiltFrom, head)
		if err == nil && ancestor {
			from = snap.BuiltFrom
		}
	}
	if from == "" {
		snap = snapshot{Files: map[string]fileFacts{}}
	}

	snap, err = rebuild(ctx, s.workDir, head, from, snap)
	if err != nil {
		return snapshot{}, domain.WrapError(err, slog.String("work_dir", s.workDir))
	}
	if err := saveSnapshot(s.file, snap); err != nil {
		return snapshot{}, err
	}
	return snap, nil
}
