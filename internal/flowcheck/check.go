package flowcheck

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/workrepo"
)

type liveText struct {
	path string
	text string
}

func liveTexts(ctx context.Context, workDir string) ([]liveText, error) {
	paths, err := workrepo.ListHead(ctx, workDir, layout.KnowledgeDir())
	if err != nil {
		return nil, err
	}
	live := []liveText{}
	for _, path := range paths {
		if !isLive(path) {
			continue
		}
		content, err := workrepo.ReadHead(ctx, workDir, path)
		if err != nil {
			return nil, err
		}
		live = append(live, liveText{path: path, text: normalize(string(content))})
	}
	return live, nil
}

func holding(live []liveText, phrase string) []string {
	wanted := normalize(phrase)
	var paths []string
	for _, text := range live {
		if strings.Contains(text.text, wanted) {
			paths = append(paths, text.path)
		}
	}
	return paths
}

func checkCases(ctx context.Context, set Set, workDir string) (map[string][]string, error) {
	live, err := liveTexts(ctx, workDir)
	if err != nil {
		return nil, err
	}
	failures := map[string][]string{}
	for _, c := range set.Cases {
		unchanged, err := unchangedReasons(ctx, c, set, workDir)
		if err != nil {
			return nil, domain.WrapError(err, slog.String("case", c.Name))
		}
		failures[c.Name] = append(phraseReasons(c, live), unchanged...)
	}
	return failures, nil
}

func phraseReasons(c Case, live []liveText) []string {
	var reasons []string
	for _, phrase := range c.Kept {
		if len(holding(live, phrase)) == 0 {
			reasons = append(reasons, `lost: "`+phrase+`"`)
		}
	}
	for _, phrase := range c.Once {
		switch paths := holding(live, phrase); {
		case len(paths) == 0:
			reasons = append(reasons, `lost: "`+phrase+`"`)
		case len(paths) > 1:
			reasons = append(reasons, "in "+strconv.Itoa(len(paths))+` texts: "`+phrase+`" (`+strings.Join(paths, ", ")+")")
		}
	}
	for _, phrase := range c.Gone {
		if paths := holding(live, phrase); len(paths) > 0 {
			reasons = append(reasons, `still there: "`+phrase+`" (`+strings.Join(paths, ", ")+")")
		}
	}
	return reasons
}

func unchangedReasons(ctx context.Context, c Case, set Set, workDir string) ([]string, error) {
	var reasons []string
	for _, ref := range c.Unchanged {
		project, file, _ := strings.Cut(ref, noteRefSeparator)
		wanted := layout.Note(project, file)
		current, err := workrepo.ReadHead(ctx, workDir, wanted)
		if errors.Is(err, domain.ErrNotFound) {
			reasons = append(reasons, "removed: "+ref)
			continue
		}
		if err != nil {
			return nil, domain.WrapError(err, slog.String("note", ref))
		}
		if slices.ContainsFunc(set.seeded(), func(seeded seededFile) bool {
			return seeded.path == wanted && seeded.content != string(current)
		}) {
			reasons = append(reasons, "changed: "+ref)
		}
	}
	return reasons, nil
}
