package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/workrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/usage"
)

const (
	claudeMD   = "# Global\n\nrules\n"
	gitRule    = "---\nname: git\ndescription: Git rules\n---\nuse small commits\n"
	goRule     = "---\napplies_to:\n  - \"**/*.go\"\n---\n# Go style\n\nbody\n"
	deploy     = "---\nname: deploy-skill\ndescription: Deploy it\n---\nsteps\n"
	deployRef  = "reference\n"
	otherSkill = "# Other skill\n"
	agentFile  = "---\nname: helper\ndescription: Helps\n---\nbody"
	notesTxt   = "plain notes\n"
	note       = "---\nname: Setup\ndescription: How the app is set up\ntype: project\n---\nbody\n"
)

var (
	instructionsPath = layout.Instructions()
	rulePath         = layout.Rule("git.md")
	goRulePath       = layout.Rule("go.md")
	deployPath       = layout.Skill("deploy")
	deployRefPath    = layout.SkillFile("deploy", "ref.md")
	otherSkillPath   = layout.Skill("other")
	agentPath        = layout.Agent("helper.md")
	notesTxtPath     = layout.Rule("notes.txt")
	notePath         = layout.Note("alpha-project", "note.md")
	archivedPath     = layout.ArchivedNote("alpha-project", "a.md")
)

type fixture struct {
	opts   Options
	origin string
}

func seedFiles() map[string]string {
	return map[string]string{
		instructionsPath: claudeMD,
		rulePath:         gitRule,
		goRulePath:       goRule,
		deployPath:       deploy,
		deployRefPath:    deployRef,
		otherSkillPath:   otherSkill,
		agentPath:        agentFile,
		notesTxtPath:     notesTxt,
		notePath:         note,
		archivedPath:     "old\n",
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
	t.Run("lists the shared files sorted by path and skips other files", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		paths := make([]string, 0, len(got.Files))
		for _, entry := range got.Files {
			paths = append(paths, entry.Path)
		}
		expected := []string{instructionsPath, agentPath, rulePath, goRulePath, deployPath, deployRefPath, otherSkillPath}
		slices.Sort(expected)
		assert.Equal(t, expected, paths)
	})

	t.Run("kinds", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, KindInstructions, entryByPath(t, got, instructionsPath).Kind)
		assert.Equal(t, KindRule, entryByPath(t, got, rulePath).Kind)
		assert.Equal(t, KindSkill, entryByPath(t, got, deployPath).Kind)
		assert.Equal(t, KindSkillFile, entryByPath(t, got, deployRefPath).Kind)
		assert.Equal(t, KindAgent, entryByPath(t, got, agentPath).Kind)
	})

	t.Run("names come from frontmatter, then the stem, then the skill directory", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, "git", entryByPath(t, got, rulePath).Name)
		assert.Equal(t, "go", entryByPath(t, got, goRulePath).Name)
		assert.Equal(t, "deploy-skill", entryByPath(t, got, deployPath).Name)
		assert.Equal(t, "other", entryByPath(t, got, otherSkillPath).Name)
		assert.Equal(t, "ref", entryByPath(t, got, deployRefPath).Name)
	})

	t.Run("descriptions fall back to the first heading, then empty", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, "Git rules", entryByPath(t, got, rulePath).Description)
		assert.Equal(t, "Go style", entryByPath(t, got, goRulePath).Description)
		assert.Equal(t, "Other skill", entryByPath(t, got, otherSkillPath).Description)
	})

	t.Run("scope and paths", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, ScopeAlways, entryByPath(t, got, instructionsPath).Scope)
		assert.Equal(t, ScopeAlways, entryByPath(t, got, rulePath).Scope)
		assert.Equal(t, []string{}, entryByPath(t, got, rulePath).Paths)
		goEntry := entryByPath(t, got, goRulePath)
		assert.Equal(t, ScopePaths, goEntry.Scope)
		assert.Equal(t, []string{"**/*.go"}, goEntry.Paths)
		assert.Equal(t, ScopeOnDemand, entryByPath(t, got, deployPath).Scope)
		assert.Equal(t, ScopeOnDemand, entryByPath(t, got, agentPath).Scope)
	})

	t.Run("bytes, lines and the always-loaded total", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		agent := entryByPath(t, got, agentPath)
		assert.Equal(t, len(agentFile), agent.Bytes)
		assert.Equal(t, 5, agent.Lines)
		assert.Equal(t, 3, entryByPath(t, got, instructionsPath).Lines)
		assert.Equal(t, len(claudeMD)+len(gitRule), got.AlwaysLoadedBytes)
	})

	t.Run("reads HEAD, not the working tree", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.WriteFile(filepath.Join(f.opts.WorkDir, filepath.FromSlash(rulePath)), []byte("edited"), 0o600))

		got, err := f.service(emptyPipeline()).List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, len(gitRule), entryByPath(t, got, rulePath).Bytes)
	})

	t.Run("skill uses come from the usage data over 30 days", func(t *testing.T) {
		f := newFixture(t)
		var window int
		src := &knowgraph.MockUsageSource{LoadFunc: func(_ context.Context, _ time.Time, windowDays int) (usage.Totals, error) {
			window = windowDays
			return usage.Totals{Paths: map[string]usage.PathUsage{layout.Skill("deploy"): {Uses: 7}}}, nil
		}}
		svc := f.service(emptyPipeline())
		svc.Usage = src

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, 30, window)
		assert.Equal(t, 7, entryByPath(t, got, deployPath).Uses)
		assert.Equal(t, 0, entryByPath(t, got, otherSkillPath).Uses)
		assert.Equal(t, 0, entryByPath(t, got, rulePath).Uses)
	})

	t.Run("unavailable usage data does not fail the listing", func(t *testing.T) {
		f := newFixture(t)
		svc := f.service(emptyPipeline())
		svc.Usage = &knowgraph.MockUsageSource{LoadFunc: func(_ context.Context, _ time.Time, _ int) (usage.Totals, error) {
			return usage.Totals{}, errors.New("no usage")
		}}

		got, err := svc.List(context.Background())

		require.NoError(t, err)
		assert.Equal(t, 0, entryByPath(t, got, deployPath).Uses)
	})

	t.Run("pending flag is set for pending and approved proposals", func(t *testing.T) {
		f := newFixture(t)
		p := &MockPipeline{ListFunc: func(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
			if *params.Status == pipeline.StatusPending {
				return []pipeline.Proposal{{Files: []pipeline.File{{TargetPath: rulePath}}}}, nil
			}
			return []pipeline.Proposal{{Files: []pipeline.File{{TargetPath: goRulePath}}}}, nil
		}}

		got, err := f.service(p).List(context.Background())

		require.NoError(t, err)
		assert.True(t, entryByPath(t, got, rulePath).PendingProposal)
		assert.True(t, entryByPath(t, got, goRulePath).PendingProposal)
		assert.False(t, entryByPath(t, got, instructionsPath).PendingProposal)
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

	t.Run("an empty store lists no files after an earlier sync", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.RemoveAll(f.origin))
		gittest.InitBareRepo(t, f.origin)
		f.opts.WorkDir = filepath.Join(t.TempDir(), "fresh")
		require.NoError(t, workrepo.EnsureWork(t.Context(), f.opts.ReposDir, f.opts.WorkDir))

		got, err := f.service(emptyPipeline()).List(t.Context())

		require.NoError(t, err)
		assert.NotNil(t, got.Files)
		assert.Empty(t, got.Files)
	})
}

func TestRead(t *testing.T) {
	t.Run("returns content and hash at HEAD", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), rulePath)

		require.NoError(t, err)
		assert.Equal(t, gitRule, got.Content)
		assert.Equal(t, Hash([]byte(gitRule)), got.SHA256)
		assert.Equal(t, rulePath, got.Path)
	})

	t.Run("a project note is allowed", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), notePath)

		require.NoError(t, err)
		assert.Equal(t, note, got.Content)
	})

	t.Run("a skill file lists the other files of the skill", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), deployPath)

		require.NoError(t, err)
		assert.Equal(t, []string{deployRefPath}, got.Siblings)
	})

	t.Run("a skill side file lists the skill itself", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), deployRefPath)

		require.NoError(t, err)
		assert.Equal(t, []string{deployPath}, got.Siblings)
	})

	t.Run("a skill with a single file has no siblings", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), otherSkillPath)

		require.NoError(t, err)
		assert.Equal(t, []string{}, got.Siblings)
	})

	t.Run("a file outside a skill has no siblings", func(t *testing.T) {
		f := newFixture(t)

		got, err := f.service(emptyPipeline()).Read(context.Background(), rulePath)

		require.NoError(t, err)
		assert.Equal(t, []string{}, got.Siblings)
	})

	t.Run("unknown file is not found", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(emptyPipeline()).Read(context.Background(), layout.Rule("none.md"))

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("a path outside the allowed locations is a validation error", func(t *testing.T) {
		f := newFixture(t)
		svc := f.service(emptyPipeline())

		_, err := svc.Read(context.Background(), archivedPath)
		require.ErrorIs(t, err, domain.ErrValidation)

		_, err = svc.Read(context.Background(), layout.RulesDir()+"/../x.md")
		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("a file of an empty store is not found", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.RemoveAll(f.origin))
		gittest.InitBareRepo(t, f.origin)
		f.opts.WorkDir = filepath.Join(t.TempDir(), "fresh")
		require.NoError(t, workrepo.EnsureWork(t.Context(), f.opts.ReposDir, f.opts.WorkDir))

		_, err := f.service(emptyPipeline()).Read(t.Context(), rulePath)

		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestDiff(t *testing.T) {
	t.Run("returns a unified diff of the two texts", func(t *testing.T) {
		got, err := Service{}.Diff(context.Background(), rulePath, "a\nb\n", "a\nc\n")

		require.NoError(t, err)
		assert.Contains(t, got, "-b")
		assert.Contains(t, got, "+c")
		assert.Contains(t, got, rulePath)
	})

	t.Run("identical texts give an empty diff", func(t *testing.T) {
		got, err := Service{}.Diff(context.Background(), rulePath, "a\n", "a\n")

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
