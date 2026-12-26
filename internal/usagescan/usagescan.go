package usagescan

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/jsonl"
	"claude-memory-sync/internal/usage"
)

const (
	maxRecentIDs  = 4096
	projectsDir   = "projects"
	memoryDir     = "memory"
	logSuffix     = ".jsonl"
	toolUseMarker = `"tool_use"`
	usageMarker   = `"usage"`
	hostMarker    = "/.claude/projects/"
	skillsDir     = "skills"
	skillFile     = "SKILL.md"
	indexFile     = "MEMORY.md"
)

type toolItem struct {
	Type  string          `json:"type"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type toolInput struct {
	FilePath string `json:"file_path"`
	Skill    string `json:"skill"`
}

type scanner struct {
	claudeDir string
	cutoff    string
	today     string
	state     State
	seen      map[string]struct{}
	file      *fileScan
}

type fileScan struct {
	slug     string
	topLevel bool
	prev     FileState
	state    FileState
}

func Scan(claudeDir string, state State, now time.Time) (State, error) {
	s := newScanner(claudeDir, state, now)

	logs, err := ListLogs(filepath.Join(claudeDir, projectsDir))
	if err != nil {
		return state, err
	}

	files := make(map[string]FileState, len(logs))
	var errs []error
	for _, rel := range logs {
		fileState, err := s.scanFile(rel)
		files[rel] = fileState
		if err != nil {
			errs = append(errs, err)
		}
	}
	s.state.Files = files
	s.prune()
	if s.state.Since == "" {
		s.state.Since = s.today
	}
	return s.state, errors.Join(errs...)
}

func newScanner(claudeDir string, state State, now time.Time) *scanner {
	if state.Files == nil {
		state.Files = map[string]FileState{}
	}
	if state.Tokens == nil {
		state.Tokens = map[string]map[string]usage.Tokens{}
	}
	if state.Counts == nil {
		state.Counts = map[string]map[string]int{}
	}
	seen := make(map[string]struct{}, len(state.Recent))
	for _, id := range state.Recent {
		seen[id] = struct{}{}
	}
	utc := now.UTC()
	return &scanner{
		claudeDir: claudeDir,
		cutoff:    utc.AddDate(0, 0, -usage.RetentionDays).Format(usage.DayLayout),
		today:     utc.Format(usage.DayLayout),
		state:     state,
		seen:      seen,
	}
}

func ListLogs(root string) ([]string, error) {
	var logs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if d.IsDir() && d.Name() == memoryDir && strings.Count(rel, string(filepath.Separator)) == 1 {
			return fs.SkipDir
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), logSuffix) {
			logs = append(logs, filepath.ToSlash(rel))
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(domain.ErrInternal, "list session logs failed", slog.String("path", root), slog.String("error", err.Error()))
	}
	return logs, nil
}

func (s *scanner) scanFile(rel string) (FileState, error) {
	prev := s.state.Files[rel]
	path := filepath.Join(s.claudeDir, projectsDir, filepath.FromSlash(rel))
	name := slog.String("file", filepath.Base(rel))

	info, err := os.Stat(path)
	if err != nil {
		return prev, domain.Error(domain.ErrInternal, "stat session log failed", name)
	}

	if info.Size() < prev.Size || info.Size() < prev.Offset || info.Size() < prev.TokenOffset {
		prev = FileState{}
	}
	prev.Size = info.Size()
	if prev.Offset == prev.Size && prev.TokenOffset == prev.Size {
		return prev, nil
	}

	from := min(prev.Offset, prev.TokenOffset)
	f, err := os.Open(path)
	if err != nil {
		return prev, domain.Error(domain.ErrInternal, "open session log failed", name)
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return prev, domain.Error(domain.ErrInternal, "seek session log failed", name, slog.Int64("offset", from))
	}

	slug, _, _ := strings.Cut(rel, "/")
	s.file = &fileScan{
		slug:     slug,
		topLevel: strings.Count(rel, "/") == 1,
		prev:     prev,
		state:    prev,
	}
	end, err := s.consume(jsonl.NewReader(f), from)
	result := s.file.state
	result.Offset = end
	result.TokenOffset = end
	if err != nil {
		return result, domain.Error(domain.ErrInternal, "read session log failed", name, slog.Int64("offset", end))
	}
	return result, nil
}

func (s *scanner) consume(reader *jsonl.Reader, offset int64) (int64, error) {
	for {
		err := reader.Next()
		if errors.Is(err, io.EOF) {
			return offset, nil
		}
		if err != nil {
			return offset, err
		}
		start := offset
		offset += reader.Consumed()
		if !reader.Oversize() {
			s.handleLine(reader.Line(), start)
		}
	}
}

func (s *scanner) lineDay(line []byte) (string, bool) {
	var head struct {
		Timestamp string `json:"timestamp"`
	}
	if err := json.Unmarshal(line, &head); err != nil || head.Timestamp == "" {
		return "", false
	}
	ts, err := time.Parse(time.RFC3339, head.Timestamp)
	if err != nil {
		return "", false
	}
	day := ts.UTC().Format(usage.DayLayout)
	if day < s.cutoff {
		return "", false
	}
	if s.state.Since == "" || day < s.state.Since {
		s.state.Since = day
	}
	return day, true
}

func (s *scanner) handleLine(line []byte, start int64) {
	day, ok := s.lineDay(line)
	if !ok {
		return
	}
	if start >= s.file.prev.Offset && bytes.Contains(line, []byte(toolUseMarker)) {
		s.handleTools(line, day)
	}
	if start >= s.file.prev.TokenOffset && bytes.Contains(line, []byte(usageMarker)) {
		s.handleTokens(line, day)
	}
}

func (s *scanner) handleTools(line []byte, day string) {
	var msg struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return
	}
	var items []toolItem
	if err := json.Unmarshal(msg.Message.Content, &items); err != nil {
		return
	}
	for _, item := range items {
		s.handleItem(item, day)
	}
}

func (s *scanner) handleTokens(line []byte, day string) {
	var msg struct {
		Type        string `json:"type"`
		IsSidechain bool   `json:"isSidechain"`
		Message     struct {
			ID    string `json:"id"`
			Usage *struct {
				Input      int `json:"input_tokens"`
				CacheWrite int `json:"cache_creation_input_tokens"`
				CacheRead  int `json:"cache_read_input_tokens"`
				Output     int `json:"output_tokens"`
			} `json:"usage"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return
	}
	id := msg.Message.ID
	if msg.Type != "assistant" || id == "" || msg.Message.Usage == nil || id == s.file.state.LastMessage {
		return
	}
	s.file.state.LastMessage = id

	u := msg.Message.Usage
	add := usage.Tokens{Requests: 1, Input: u.Input, CacheWrite: u.CacheWrite, CacheRead: u.CacheRead, Output: u.Output}
	if s.file.topLevel && !msg.IsSidechain && !s.file.state.Started {
		s.file.state.Started = true
		add.Sessions = 1
		add.StartContext = u.Input + u.CacheWrite + u.CacheRead
	}
	days := s.state.Tokens[s.file.slug]
	if days == nil {
		days = map[string]usage.Tokens{}
		s.state.Tokens[s.file.slug] = days
	}
	days[day] = days[day].Add(add)
}

func (s *scanner) handleItem(item toolItem, day string) {
	if item.Type != "tool_use" || item.ID == "" || !s.firstSight(item.ID) {
		return
	}
	var input toolInput
	if err := json.Unmarshal(item.Input, &input); err != nil {
		return
	}

	var path string
	var ok bool
	switch item.Name {
	case "Read":
		path, ok = memoryPath(input.FilePath)
	case "Skill":
		path, ok = s.skillPath(input.Skill)
	}
	if !ok {
		return
	}
	if s.state.Counts[path] == nil {
		s.state.Counts[path] = map[string]int{}
	}
	s.state.Counts[path][day]++
}

func (s *scanner) firstSight(id string) bool {
	if _, ok := s.seen[id]; ok {
		return false
	}
	s.seen[id] = struct{}{}
	s.state.Recent = append(s.state.Recent, id)
	if len(s.state.Recent) > maxRecentIDs {
		delete(s.seen, s.state.Recent[0])
		s.state.Recent = s.state.Recent[1:]
	}
	return true
}

func memoryPath(filePath string) (string, bool) {
	idx := strings.LastIndex(filepath.ToSlash(filePath), hostMarker)
	if idx < 0 {
		return "", false
	}
	rest := filepath.ToSlash(filePath)[idx+len(hostMarker):]
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] != memoryDir || parts[2] == indexFile {
		return "", false
	}
	path := projectsDir + "/" + parts[0] + "/" + memoryDir + "/" + parts[2]
	return path, usage.ValidPath(path)
}

func (s *scanner) skillPath(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, `:/\`) || name == "." || name == ".." {
		return "", false
	}
	info, err := os.Stat(filepath.Join(s.claudeDir, skillsDir, name, skillFile))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	path := "global/skills/" + name + "/" + skillFile
	return path, usage.ValidPath(path)
}

func (s *scanner) prune() {
	s.pruneCounts()
	s.pruneTokens()
}

func (s *scanner) pruneCounts() {
	for path, days := range s.state.Counts {
		for day := range days {
			if day < s.cutoff {
				delete(days, day)
			}
		}
		if len(days) == 0 {
			delete(s.state.Counts, path)
		}
	}
}

func (s *scanner) pruneTokens() {
	for slug, days := range s.state.Tokens {
		for day := range days {
			if day < s.cutoff {
				delete(days, day)
			}
		}
		if len(days) == 0 {
			delete(s.state.Tokens, slug)
		}
	}
}
