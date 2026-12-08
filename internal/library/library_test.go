package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/usage"
)

const (
	claudeMD   = "# Global\n\nrules\n"
	gitRule    = "---\nname: git\ndescription: Git rules\n---\nuse small commits\n"
	goRule     = "---\npaths:\n  - \"**/*.go\"\n---\n# Go style\n\nbody\n"
	deploy     = "---\nname: deploy-skill\ndescription: Deploy it\n---\nsteps\n"
	deployRef  = "reference\n"
	otherSkill = "# Other skill\n"
	agentFile  = "---\nname: helper\ndescription: Helps\n---\nbody"
	notesTxt   = "plain notes\n"
	note       = "---\nname: Setup\ndescription: How the app is set up\nmetadata:\n  type: project\n---\nbody\n"
)

type fixture struct {
	opts   Options
	origin string
}

func seedFiles() map[string]string {
	return map[string]string{
		"global/CLAUDE.md":                          claudeMD,
		"global/rules/git.md":                       gitRule,
		"global/rules/go.md":                        goRule,
		"global/skills/deploy/SKILL.md":             deploy,
		"global/skills/deploy/ref.md":               deployRef,
		"global/skills/other/SKILL.md":              otherSkill,
		"global/agents/helper.md":                   agentFile,
		"global/notes.txt":                          notesTxt,
		"projects/HOME-dev-app/memory/note.md":      note,
		"projects/HOME-dev-app/memory/MEMORY.md":    "# Memory\n",
		"archive/projects/HOME-dev-app/memory/a.md": "old\n",
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	origin := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, origin)

	workDir := filepath.Join(t.TempDir(), "work")
	gittest.RunGit(t, "", nil, "clone", origin, workDir)
	gittest.RunGit(t, workDir, nil, "config", "user.name", "memory-synthesizer")
	gittest.RunGit(t, workDir, nil, "config", "user.email", "memory-synthesizer@local")
	for name, content := range seedFiles() {
		full := filepath.Join(workDir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}
	gittest.RunGit(t, workDir, nil, "add", "-A")
	gittest.RunGit(t, workDir, nil, "commit", "-m", "seed")
	gittest.RunGit(t, workDir, nil, "push", "origin", "main")

	return fixture{
		opts:   Options{WorkDir: workDir, ReposDir: reposDir, Lock: filepath.Join(t.TempDir(), "canonical.lock")},
		origin: origin,
	}
}

func (f fixture) service(p Pipeline) Service {
	return Service{Pipeline: p, Options: f.opts}
}

func (f fixture) originHead(t *testing.T) string {
	t.Helper()
	return strings.TrimSpace(gittest.RunGit(t, f.origin, nil, "rev-parse", "main"))
}

func (f fixture) originFile(t *testing.T, name string) string {
	t.Helper()
	return gittest.RunGit(t, f.origin, nil, "show", "main:"+name)
}

func emptyPipeline() *MockPipeline {
	return &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
		return nil, nil
	}}
}

func entryByPath(t *testing.T, listing Listing, p string) Entry {
	t.Helper()
	for _, entry := range listing.Files {
		if entry.Path == p {
			return entry
		}
	}
	require.Failf(t, "entry not listed", "path %s", p)
	return Entry{}
}

func TestList(t *testing.T) {
	t.Run("lists every file under global sorted by path", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		paths := make([]string, 0, len(got.Files))
		for _, entry := range got.Files {
			paths = append(paths, entry.Path)
		}
		assert.Equal(t, []string{
			"global/CLAUDE.md",
			"global/agents/helper.md",
			"global/notes.txt",
			"global/rules/git.md",
			"global/rules/go.md",
			"global/skills/deploy/SKILL.md",
			"global/skills/deploy/ref.md",
			"global/skills/other/SKILL.md",
		}, paths)
	})

	t.Run("kinds", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, KindClaudeMD, entryByPath(t, got, "global/CLAUDE.md").Kind)
		assert.Equal(t, KindRule, entryByPath(t, got, "global/rules/git.md").Kind)
		assert.Equal(t, KindSkill, entryByPath(t, got, "global/skills/deploy/SKILL.md").Kind)
		assert.Equal(t, KindSkillFile, entryByPath(t, got, "global/skills/deploy/ref.md").Kind)
		assert.Equal(t, KindAgent, entryByPath(t, got, "global/agents/helper.md").Kind)
		assert.Equal(t, KindOther, entryByPath(t, got, "global/notes.txt").Kind)
	})

	t.Run("names come from frontmatter, then the stem, then the skill directory", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, "git", entryByPath(t, got, "global/rules/git.md").Name)
		assert.Equal(t, "go", entryByPath(t, got, "global/rules/go.md").Name)
		assert.Equal(t, "deploy-skill", entryByPath(t, got, "global/skills/deploy/SKILL.md").Name)
		assert.Equal(t, "other", entryByPath(t, got, "global/skills/other/SKILL.md").Name)
		assert.Equal(t, "ref", entryByPath(t, got, "global/skills/deploy/ref.md").Name)
	})

	t.Run("descriptions fall back to the first heading, then empty", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, "Git rules", entryByPath(t, got, "global/rules/git.md").Description)
		assert.Equal(t, "Go style", entryByPath(t, got, "global/rules/go.md").Description)
		assert.Equal(t, "Other skill", entryByPath(t, got, "global/skills/other/SKILL.md").Description)
		assert.Empty(t, entryByPath(t, got, "global/notes.txt").Description)
	})

	t.Run("scope and paths", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, ScopeAlways, entryByPath(t, got, "global/CLAUDE.md").Scope)
		assert.Equal(t, ScopeAlways, entryByPath(t, got, "global/rules/git.md").Scope)
		assert.Equal(t, []string{}, entryByPath(t, got, "global/rules/git.md").Paths)
		goEntry := entryByPath(t, got, "global/rules/go.md")
		assert.Equal(t, ScopePaths, goEntry.Scope)
		assert.Equal(t, []string{"**/*.go"}, goEntry.Paths)
		assert.Equal(t, ScopeOnDemand, entryByPath(t, got, "global/skills/deploy/SKILL.md").Scope)
		assert.Equal(t, ScopeOnDemand, entryByPath(t, got, "global/agents/helper.md").Scope)
	})

	t.Run("bytes, lines and the always-loaded total", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		agent := entryByPath(t, got, "global/agents/helper.md")
		assert.Equal(t, len(agentFile), agent.Bytes)
		assert.Equal(t, 5, agent.Lines)
		assert.Equal(t, 3, entryByPath(t, got, "global/CLAUDE.md").Lines)
		assert.Equal(t, len(claudeMD)+len(gitRule), got.AlwaysLoadedBytes)
	})

	t.Run("reads HEAD, not the working tree", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.WriteFile(filepath.Join(f.opts.WorkDir, "global", "rules", "git.md"), []byte("edited"), 0o600))

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, len(gitRule), entryByPath(t, got, "global/rules/git.md").Bytes)
	})

	t.Run("skill uses come from the usage data over 30 days", func(t *testing.T) {
		f := newFixture(t)
		var window int
		src := &knowgraph.MockUsageSource{LoadFunc: func(_ context.Context, _ time.Time, windowDays int) (usage.Totals, error) {
			window = windowDays
			return usage.Totals{Paths: map[string]usage.PathUsage{"global/skills/deploy/SKILL.md": {Uses: 7}}}, nil
		}}
		svc := f.service(emptyPipeline())
		svc.Usage = src

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, 30, window)
		assert.Equal(t, 7, entryByPath(t, got, "global/skills/deploy/SKILL.md").Uses)
		assert.Equal(t, 0, entryByPath(t, got, "global/skills/other/SKILL.md").Uses)
		assert.Equal(t, 0, entryByPath(t, got, "global/rules/git.md").Uses)
	})

	t.Run("unavailable usage data does not fail the listing", func(t *testing.T) {
		f := newFixture(t)
		svc := f.service(emptyPipeline())
		svc.Usage = &knowgraph.MockUsageSource{LoadFunc: func(_ context.Context, _ time.Time, _ int) (usage.Totals, error) {
			return usage.Totals{}, errors.New("no usage")
		}}

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, 0, entryByPath(t, got, "global/skills/deploy/SKILL.md").Uses)
	})

	t.Run("pending flag is set for pending and approved proposals", func(t *testing.T) {
		f := newFixture(t)
		p := &MockPipeline{ListFunc: func(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
			if *params.Status == pipeline.StatusPending {
				return []pipeline.Proposal{{Files: []pipeline.File{{TargetPath: "global/rules/git.md"}}}}, nil
			}
			return []pipeline.Proposal{{Files: []pipeline.File{{TargetPath: "global/rules/go.md"}}}}, nil
		}}

		got, err := f.service(p).List(context.Background())

		require.NoError(t, err)
		assert.True(t, entryByPath(t, got, "global/rules/git.md").PendingProposal)
		assert.True(t, entryByPath(t, got, "global/rules/go.md").PendingProposal)
		assert.False(t, entryByPath(t, got, "global/CLAUDE.md").PendingProposal)
		assert.Len(t, p.ListCalls(), 2)
	})

	t.Run("a failing proposal list fails the request", func(t *testing.T) {
		f := newFixture(t)
		p := &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}}

		_, err := f.service(p).List(context.Background())

		require.ErrorIs(t, err, domain.ErrUpstream)
	})
}

func TestRead(t *testing.T) {
	t.Run("returns content and hash at HEAD", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), "global/rules/git.md")

		require.NoError(t, err)
		assert.Equal(t, gitRule, got.Content)
		assert.Equal(t, Hash([]byte(gitRule)), got.SHA256)
		assert.Equal(t, "global/rules/git.md", got.Path)
	})

	t.Run("a project memory note is allowed", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), "projects/HOME-dev-app/memory/note.md")

		require.NoError(t, err)
		assert.Equal(t, note, got.Content)
	})

	t.Run("unknown file is not found", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(emptyPipeline()).Read(context.Background(), "global/rules/none.md")

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("a path outside the allowed locations is a validation error", func(t *testing.T) {
		f := newFixture(t)
		svc := f.service(emptyPipeline())

		_, err := svc.Read(context.Background(), "archive/projects/HOME-dev-app/memory/a.md")
		require.ErrorIs(t, err, domain.ErrValidation)

		_, err = svc.Read(context.Background(), "projects/HOME-dev-app/memory/MEMORY.md")
		require.ErrorIs(t, err, domain.ErrValidation)

		_, err = svc.Read(context.Background(), "global/../x.md")
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestDiff(t *testing.T) {
	t.Run("returns a unified diff of the two texts", func(t *testing.T) {
		got, err := Service{}.Diff(context.Background(), "global/rules/git.md", "a\nb\n", "a\nc\n")

		require.NoError(t, err)
		assert.Contains(t, got, "-b")
		assert.Contains(t, got, "+c")
		assert.Contains(t, got, "global/rules/git.md")
	})

	t.Run("identical texts give an empty diff", func(t *testing.T) {
		got, err := Service{}.Diff(context.Background(), "global/rules/git.md", "a\n", "a\n")

		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestServiceCreatesMissingWorkRepo(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.opts.WorkDir = filepath.Join(t.TempDir(), "fresh")
	svc := Service{Pipeline: &MockPipeline{ListFunc: func(context.Context, client.ListParams) ([]pipeline.Proposal, error) {
		return nil, nil
	}}, Options: f.opts}

	listing, err := svc.List(t.Context())

	require.NoError(t, err)
	assert.NotEmpty(t, listing.Files)
}
