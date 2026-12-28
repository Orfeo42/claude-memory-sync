package dream

import (
	"log/slog"
	"slices"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
)

func SetDates(changes []Change, facts Facts) ([]Change, error) {
	dated := slices.Clone(changes)
	for i, change := range dated {
		parts := []time.Time{facts.Entries[change.File].Updated}
		switch change.Kind {
		case KindMerge:
			for _, name := range change.From {
				parts = append(parts, facts.Entries[name].Updated)
			}
		case KindMergeInto:
			target, err := ReadEntries(facts.WorkDir, change.Target)
			if err != nil {
				return nil, domain.WrapError(err, slog.String("target", change.Target))
			}
			parts = append(parts, target[change.File].Updated)
		case KindRewrite:
		case KindMove, KindArchive:
			continue
		}
		dated[i].Content = frontmatter.SetUpdated(change.Content, frontmatter.Newest(parts...))
	}
	return dated, nil
}
