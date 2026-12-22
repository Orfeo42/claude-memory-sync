package knowgraph

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/topics"
	"claude-memory-sync/internal/usage"
)

func TestStoreSearch(t *testing.T) {
	ctx := t.Context()
	noteOne := layout.Note("alpha", "one.md")
	noteTwo := layout.Note("alpha", "two.md")
	noteThree := layout.Note("beta", "three.md")
	rule := layout.Rule("four.md")
	topic := topics.Path("storage")

	dir := newRepo(ctx, t)
	commit(ctx, t, dir, map[string]string{
		noteOne:   "---\nname: charlie\ndescription: Postgres backups\n---\n[[Alpha]] [[Bravo]] [[missing]]\n",
		noteTwo:   "---\nname: Alpha\n---\n" + strings.Repeat("long body ", 20) + "\n",
		noteThree: "---\nname: Bravo\n---\nshort\n",
		rule:      "---\nname: Delta\n---\nrule\n",
	})
	commit(ctx, t, dir, map[string]string{
		topic: "---\nname: storage\ndescription: Where data lives\ntype: topic\n---\n## Entries\n\n- " + noteTwo + "\n",
	})
	source := &MockUsageSource{LoadFunc: func(context.Context, time.Time, int) (usage.Totals, error) {
		return usage.Totals{Paths: map[string]usage.PathUsage{rule: {Uses: 9}, noteThree: {Uses: 3}}}, nil
	}}
	store := newStoreFor(t, dir)
	store.usage = source

	search := func(t *testing.T, query SearchQuery) SearchResult {
		t.Helper()
		if query.Limit == 0 {
			query.Limit = 50
		}
		result, err := store.Search(ctx, query)
		require.NoError(t, err)
		return result
	}
	ids := func(nodes []Node) []string {
		got := make([]string, 0, len(nodes))
		for _, node := range nodes {
			got = append(got, node.ID)
		}
		return got
	}

	t.Run("empty query returns every node by name ignoring case without project nodes", func(t *testing.T) {
		got := search(t, SearchQuery{})
		assert.Equal(t, 5, got.Total)
		assert.Equal(t, []string{noteTwo, noteThree, noteOne, rule, topic}, ids(got.Nodes))
		for _, node := range got.Nodes {
			assert.NotEqual(t, KindProject, node.Kind)
		}
	})

	t.Run("projects are distinct sorted and ignore filters", func(t *testing.T) {
		got := search(t, SearchQuery{Text: "no such word"})
		assert.Equal(t, []string{GlobalProject, "alpha", "beta"}, got.Projects)
		assert.Zero(t, got.Total)
		assert.NotNil(t, got.Nodes)
	})

	t.Run("text is trimmed and case insensitive over name and description", func(t *testing.T) {
		assert.Equal(t, []string{noteOne}, ids(search(t, SearchQuery{Text: "  CHARLIE  "}).Nodes))
		assert.Equal(t, []string{noteOne}, ids(search(t, SearchQuery{Text: "postgres"}).Nodes))
	})

	t.Run("text matches id and topic slug", func(t *testing.T) {
		assert.Equal(t, []string{noteThree}, ids(search(t, SearchQuery{Text: "three.md"}).Nodes))
		assert.Equal(t, []string{noteTwo, topic}, ids(search(t, SearchQuery{Text: "storage"}).Nodes))
	})

	t.Run("every word must occur", func(t *testing.T) {
		assert.Equal(t, []string{noteOne}, ids(search(t, SearchQuery{Text: "backups charlie"}).Nodes))
		assert.Empty(t, search(t, SearchQuery{Text: "backups bravo"}).Nodes)
	})

	t.Run("filters", func(t *testing.T) {
		assert.Equal(t, []string{noteTwo, noteOne}, ids(search(t, SearchQuery{Project: "alpha"}).Nodes))
		assert.Equal(t, []string{rule, topic}, ids(search(t, SearchQuery{Kinds: []NodeKind{KindRule, KindTopic}}).Nodes))
		assert.Equal(t, []string{noteOne}, ids(search(t, SearchQuery{Broken: true}).Nodes))
		assert.Empty(t, search(t, SearchQuery{Orphans: true}).Nodes)
	})

	t.Run("global project selects global files without topics", func(t *testing.T) {
		got := search(t, SearchQuery{Project: GlobalProject})
		assert.Equal(t, []string{rule}, ids(got.Nodes))
		assert.Equal(t, 1, got.Total)
	})

	t.Run("filters combine with text", func(t *testing.T) {
		got := search(t, SearchQuery{Text: "a", Project: "alpha", Kinds: []NodeKind{KindMemory}, Broken: true})
		assert.Equal(t, []string{noteOne}, ids(got.Nodes))
		assert.Equal(t, 1, got.Total)
	})

	t.Run("sorts descending with ties by name", func(t *testing.T) {
		assert.Equal(t, noteTwo, search(t, SearchQuery{Sort: SortSize}).Nodes[0].ID)
		assert.Equal(t, []string{rule, noteThree, noteTwo, noteOne, topic}, ids(search(t, SearchQuery{Sort: SortUses}).Nodes))
		assert.Equal(t, []string{noteTwo, noteOne, noteThree, topic, rule}, ids(search(t, SearchQuery{Sort: SortConnections}).Nodes))
		assert.Equal(t, []string{noteTwo, noteThree, noteOne, rule, topic}, ids(search(t, SearchQuery{Sort: SortName}).Nodes))
	})

	t.Run("usage overlay is applied", func(t *testing.T) {
		assert.Equal(t, 9, search(t, SearchQuery{Sort: SortUses}).Nodes[0].Uses)
	})

	t.Run("paging keeps total", func(t *testing.T) {
		got := search(t, SearchQuery{Limit: 2, Offset: 2})
		assert.Equal(t, 5, got.Total)
		assert.Equal(t, []string{noteOne, rule}, ids(got.Nodes))
		assert.Equal(t, []string{topic}, ids(search(t, SearchQuery{Limit: 2, Offset: 4}).Nodes))
	})

	t.Run("offset past the end is an empty array", func(t *testing.T) {
		got := search(t, SearchQuery{Offset: 100})
		assert.Equal(t, 5, got.Total)
		raw, err := json.Marshal(got)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"nodes":[]`)
	})

	t.Run("sort by updated puts the newest commit first", func(t *testing.T) {
		updated := newRepo(ctx, t)
		commit(ctx, t, updated, map[string]string{noteOne: "one\n"})
		t.Setenv("GIT_COMMITTER_DATE", "2030-01-01T00:00:00Z")
		commit(ctx, t, updated, map[string]string{noteTwo: "two\n"})

		got, err := newStoreFor(t, updated).Search(ctx, SearchQuery{Sort: SortUpdated, Limit: 50})
		require.NoError(t, err)
		assert.Equal(t, []string{noteTwo, noteOne}, ids(got.Nodes))
	})

	t.Run("empty repo gives empty arrays", func(t *testing.T) {
		empty := newRepo(ctx, t)
		commit(ctx, t, empty, map[string]string{"README.md": "x\n"})
		got, err := newStoreFor(t, empty).Search(ctx, SearchQuery{Limit: 50})
		require.NoError(t, err)
		raw, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `{"total":0,"projects":[],"nodes":[]}`, string(raw))
	})

	t.Run("missing repo is not found", func(t *testing.T) {
		_, err := newStoreFor(t, newRepo(ctx, t)).Search(ctx, SearchQuery{Limit: 50})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
