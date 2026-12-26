package claudelog

import (
	"errors"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/projectslug"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/usagescan"
)

const (
	projectsDir   = "projects"
	logSuffix     = ".jsonl"
	mainLog       = "main"
	subagentsDir  = "subagents"
	subagentStart = "agent-"

	mainLogSegments        = 2
	minSubagentLogSegments = 4
)

var subagentIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (r Reader) Logs(root string) ([]sessionextract.Log, error) {
	projects := filepath.Join(root, projectsDir)
	rels, err := usagescan.ListLogs(projects)
	if err != nil {
		return nil, err
	}

	var logs []sessionextract.Log
	var errs []error
	for _, rel := range rels {
		log, ok := parseLogPath(rel)
		if !ok {
			continue
		}
		slug, _, _ := strings.Cut(rel, "/")
		log.Project, ok = projectslug.Key(slug, r.slugPrefix)
		if !ok {
			continue
		}
		log.Rel = path.Join(projectsDir, rel)
		info, err := os.Stat(filepath.Join(projects, filepath.FromSlash(rel)))
		if err != nil {
			errs = append(errs, domain.Error(domain.ErrInternal, "stat session log failed", slog.String("file", log.Rel), slog.String("cause", err.Error())))
			continue
		}
		log.Size = info.Size()
		log.ModTime = info.ModTime()
		logs = append(logs, log)
	}
	return logs, errors.Join(errs...)
}

func parseLogPath(rel string) (sessionextract.Log, bool) {
	parts := strings.Split(rel, "/")
	file, isLog := strings.CutSuffix(parts[len(parts)-1], logSuffix)
	if !isLog {
		return sessionextract.Log{}, false
	}
	log := sessionextract.Log{Name: mainLog}
	switch {
	case len(parts) == mainLogSegments:
		log.Session = file
	case len(parts) >= minSubagentLogSegments:
		id, isAgent := strings.CutPrefix(file, subagentStart)
		if parts[2] != subagentsDir || !isAgent || !subagentIDPattern.MatchString(id) {
			return sessionextract.Log{}, false
		}
		log.Session = parts[1]
		log.Name = file
	default:
		return sessionextract.Log{}, false
	}
	id, err := uuid.Parse(log.Session)
	return log, err == nil && id.String() == log.Session
}
