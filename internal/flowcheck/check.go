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

const (
	noteRemoved   = "removed"
	noteChanged   = "changed"
	noteUntouched = "untouched"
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
		notes, err := noteReasons(ctx, c, set, workDir)
		if err != nil {
			return nil, domain.WrapError(err, slog.String("case", c.Name))
		}
		failures[c.Name] = append(phraseReasons(c, live), notes...)
	}
	return failures, nil
}

func phraseReasons(c Case, live []liveText) []string {
	var reasons []string
	for _, phrase := range slices.Concat(c.Kept, c.Once) {
		if len(holding(live, phrase)) == 0 {
			reasons = append(reasons, `lost: "`+phrase+`"`)
		}
	}
	for _, phrase := range slices.Concat(c.Once, c.AtMostOnce) {
		if paths := holding(live, phrase); len(paths) > 1 {
			reasons = append(reasons, "in "+strconv.Itoa(len(paths))+` texts: "`+phrase+`" (`+strings.Join(paths, ", ")+")")
		}
	}
	for _, phrase := range c.Gone {
		if paths := holding(live, phrase); len(paths) > 0 {
			reasons = append(reasons, `still there: "`+phrase+`" (`+strings.Join(paths, ", ")+")")
		}
	}
	for _, phrase := range c.OnlyInNotes {
		paths := slices.DeleteFunc(holding(live, phrase), func(path string) bool {
			return layout.Classify(path).Kind == layout.KindNote
		})
		if len(paths) > 0 {
			reasons = append(reasons, `outside the notes: "`+phrase+`" (`+strings.Join(paths, ", ")+")")
		}
	}
	return reasons
}

func noteReasons(ctx context.Context, c Case, set Set, workDir string) ([]string, error) {
	var reasons []string
	for _, ref := range c.Unchanged {
		state, err := againstSeed(ctx, set, workDir, ref)
		if err != nil {
			return nil, err
		}
		if state != noteUntouched {
			reasons = append(reasons, state+": "+ref)
		}
	}
	for _, ref := range c.Replaced {
		state, err := againstSeed(ctx, set, workDir, ref)
		if err != nil {
			return nil, err
		}
		if state == noteUntouched {
			reasons = append(reasons, state+": "+ref)
		}
	}
	return reasons, nil
}

func againstSeed(ctx context.Context, set Set, workDir, ref string) (string, error) {
	project, file, _ := strings.Cut(ref, noteRefSeparator)
	wanted := layout.Note(project, file)
	current, err := workrepo.ReadHead(ctx, workDir, wanted)
	if errors.Is(err, domain.ErrNotFound) {
		return noteRemoved, nil
	}
	if err != nil {
		return "", domain.WrapError(err, slog.String("note", ref))
	}
	if slices.ContainsFunc(set.seeded(), func(seeded seededFile) bool {
		return seeded.path == wanted && seeded.content != string(current)
	}) {
		return noteChanged, nil
	}
	return noteUntouched, nil
}
