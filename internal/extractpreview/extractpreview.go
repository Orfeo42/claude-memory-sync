package extractpreview

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/usagescan"
)

const (
	projectsDir = "projects"
	droppedFile = "dropped.jsonl"
	maxWorkers  = 4
	dirMode     = 0o700
	fileMode    = 0o600
)

type Options struct {
	ClaudeDir    string
	OutDir       string
	Project      string
	KnownSecrets []string
}

type logFile struct {
	rel  string
	size int64
}

type logResult struct {
	done            bool
	stats           sessionextract.Stats
	extractBytes    int64
	compressedBytes int64
	dropped         []sessionextract.Drop
	err             error
}

type droppedLine struct {
	Log string `json:"log"`
	sessionextract.Drop
}

type cancelReader struct {
	done   <-chan struct{}
	reader io.Reader
}

func (r cancelReader) Read(p []byte) (int, error) {
	select {
	case <-r.done:
		return 0, context.Canceled
	default:
		return r.reader.Read(p)
	}
}

func Run(ctx context.Context, opts Options) (Report, error) {
	outDir, err := checkOutDir(opts.ClaudeDir, opts.OutDir)
	if err != nil {
		return Report{}, err
	}
	projects := filepath.Join(opts.ClaudeDir, projectsDir)
	logs, err := selectLogs(projects, opts.Project)
	if err != nil {
		return Report{}, err
	}
	if err := os.MkdirAll(outDir, dirMode); err != nil {
		return Report{}, domain.Error(domain.ErrInternal, "create output dir failed", slog.String("dir", outDir), slog.String("cause", err.Error()))
	}

	extractors := make([]*sessionextract.Extractor, max(1, min(maxWorkers, runtime.NumCPU(), len(logs))))
	for i := range extractors {
		extractor, err := sessionextract.New(opts.KnownSecrets)
		if err != nil {
			return Report{}, err
		}
		extractors[i] = extractor
	}
	results := extractAll(ctx, extractors, projects, outDir, logs)

	report, errs := summarize(logs, results)
	report.KnownSecrets = extractors[0].KnownSecrets()
	if err := writeDropped(outDir, logs, results); err != nil {
		errs = append(errs, err)
	}
	if ctx.Err() != nil {
		errs = append(errs, domain.Error(ctx.Err(), "extract preview interrupted"))
	}
	return report, errors.Join(errs...)
}

func extractAll(ctx context.Context, extractors []*sessionextract.Extractor, projects, outDir string, logs []logFile) []logResult {
	queue := make(chan int, len(logs))
	for i := range logs {
		queue <- i
	}
	close(queue)

	results := make([]logResult, len(logs))
	var workers sync.WaitGroup
	for _, extractor := range extractors {
		workers.Go(func() {
			for i := range queue {
				if ctx.Err() != nil {
					return
				}
				results[i] = extractLog(ctx, extractor, projects, outDir, logs[i].rel)
			}
		})
	}
	workers.Wait()
	return results
}

func checkOutDir(claudeDir, outDir string) (string, error) {
	resolved, err := resolvePath(outDir)
	if err != nil {
		return "", err
	}
	claude, err := resolvePath(claudeDir)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(claude, resolved); err == nil && filepath.IsLocal(rel) {
		return "", domain.Error(domain.ErrValidation, "output dir lies inside the Claude dir", slog.String("dir", resolved))
	}

	entries, err := os.ReadDir(resolved)
	if errors.Is(err, fs.ErrNotExist) {
		return resolved, nil
	}
	if err != nil {
		return "", domain.Error(domain.ErrValidation, "output path is not a readable directory", slog.String("dir", resolved), slog.String("cause", err.Error()))
	}
	if len(entries) > 0 {
		return "", domain.Error(domain.ErrValidation, "output dir is not empty", slog.String("dir", resolved))
	}
	return resolved, nil
}

func resolvePath(path string) (string, error) {
	existing, err := filepath.Abs(path)
	if err != nil {
		return "", domain.Error(domain.ErrInternal, "resolve path failed", slog.String("path", path), slog.String("cause", err.Error()))
	}
	missing := ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(resolved, missing), nil
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", domain.Error(domain.ErrValidation, "resolve path failed", slog.String("path", path), slog.String("cause", err.Error()))
		}
		missing = filepath.Join(filepath.Base(existing), missing)
		existing = parent
	}
}

func selectLogs(projects, project string) ([]logFile, error) {
	rels, err := usagescan.ListLogs(projects)
	if err != nil {
		return nil, err
	}

	logs := make([]logFile, 0, len(rels))
	for _, rel := range rels {
		slug, _, nested := strings.Cut(rel, "/")
		if !nested || (project != "" && slug != project) {
			continue
		}
		log := logFile{rel: rel}
		if info, err := os.Stat(filepath.Join(projects, filepath.FromSlash(rel))); err == nil {
			log.size = info.Size()
		}
		logs = append(logs, log)
	}
	if len(logs) == 0 {
		return nil, domain.Error(domain.ErrValidation, "no session logs found", slog.String("path", projects), slog.String("project", project))
	}
	slices.SortStableFunc(logs, func(a, b logFile) int { return cmp.Compare(b.size, a.size) })
	return logs, nil
}

func extractLog(ctx context.Context, extractor *sessionextract.Extractor, projects, outDir, rel string) logResult {
	name := filepath.FromSlash(rel)
	source, err := os.Open(filepath.Join(projects, name))
	if err != nil {
		return logResult{done: true, err: domain.Error(domain.ErrInternal, "open session log failed", slog.String("file", rel), slog.String("cause", err.Error()))}
	}
	defer source.Close()

	extract, err := extractor.Read(cancelReader{done: ctx.Done(), reader: source})
	if ctx.Err() != nil {
		return logResult{}
	}
	if err != nil {
		return logResult{done: true, err: domain.Error(domain.ErrInternal, "read session log failed", slog.String("file", rel), slog.String("cause", err.Error()))}
	}
	result := logResult{done: true, stats: extract.Stats, dropped: extract.Dropped}
	if len(extract.Entries) == 0 {
		return result
	}

	var content, compressed bytes.Buffer
	encoder := json.NewEncoder(&content)
	for _, entry := range extract.Entries {
		if err := encoder.Encode(entry); err != nil {
			return logResult{done: true, err: domain.Error(domain.ErrInternal, "encode session extract failed", slog.String("file", rel), slog.String("cause", err.Error()))}
		}
	}
	zipper := gzip.NewWriter(&compressed)
	_, writeErr := zipper.Write(content.Bytes())
	if err := errors.Join(writeErr, zipper.Close()); err != nil {
		return logResult{done: true, err: domain.Error(domain.ErrInternal, "compress session extract failed", slog.String("file", rel), slog.String("cause", err.Error()))}
	}

	target := filepath.Join(outDir, name)
	err = os.MkdirAll(filepath.Dir(target), dirMode)
	if err == nil {
		err = os.WriteFile(target, content.Bytes(), fileMode)
	}
	if err != nil {
		return logResult{done: true, err: domain.Error(domain.ErrInternal, "write session extract failed", slog.String("file", rel), slog.String("cause", err.Error()))}
	}
	result.extractBytes = int64(content.Len())
	result.compressedBytes = int64(compressed.Len())
	return result
}

func summarize(logs []logFile, results []logResult) (Report, []error) {
	projects := map[string]ProjectReport{}
	var errs []error
	reasons := map[string]int{}
	for i, result := range results {
		if !result.done {
			continue
		}
		slug, rest, _ := strings.Cut(logs[i].rel, "/")
		project := projects[slug]
		project.Project = slug
		switch {
		case result.err != nil:
			project.Failed++
			errs = append(errs, result.err)
		case strings.Contains(rest, "/"):
			project.SubagentSessions++
		default:
			project.Sessions++
		}
		for _, drop := range result.dropped {
			reasons[drop.Reason]++
		}
		if result.err == nil {
			project.add(ProjectReport{
				Stats:           result.stats,
				SourceBytes:     logs[i].size,
				ExtractBytes:    result.extractBytes,
				CompressedBytes: result.compressedBytes,
			})
		}
		projects[slug] = project
	}

	report := Report{Reasons: reasons}
	for _, project := range projects {
		report.Projects = append(report.Projects, project)
	}
	slices.SortFunc(report.Projects, func(a, b ProjectReport) int { return cmp.Compare(a.Project, b.Project) })
	return report, errs
}

func writeDropped(outDir string, logs []logFile, results []logResult) error {
	order := make([]int, len(logs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(logs[a].rel, logs[b].rel) })

	var content bytes.Buffer
	encoder := json.NewEncoder(&content)
	for _, i := range order {
		for _, drop := range results[i].dropped {
			if err := encoder.Encode(droppedLine{Log: logs[i].rel, Drop: drop}); err != nil {
				return domain.Error(domain.ErrInternal, "encode dropped entry failed", slog.String("file", logs[i].rel), slog.String("cause", err.Error()))
			}
		}
	}
	if content.Len() == 0 {
		return nil
	}
	if err := os.WriteFile(filepath.Join(outDir, droppedFile), content.Bytes(), fileMode); err != nil {
		return domain.Error(domain.ErrInternal, "write dropped entries failed", slog.String("dir", outDir), slog.String("cause", err.Error()))
	}
	return nil
}
