package proposalapply

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/pipeline"
)

func TestApplyApproved(t *testing.T) {
	t.Run("commits marks applied and pushes once", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		bare, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{ruleProposal("p1", "one.md", "one\n"), ruleProposal("p2", "two.md", "two\n")}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"p1", "p2"}, result.Applied)
		assert.Empty(t, result.Failed)
		assert.Equal(t, []AppliedProposal{
			{ID: "p1", Kind: pipeline.KindRule, Name: "one.md", Targets: []string{layout.Rule("one.md")}},
			{ID: "p2", Kind: pipeline.KindRule, Name: "two.md", Targets: []string{layout.Rule("two.md")}},
		}, result.AppliedProposals)

		head := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.Equal(t, head, strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main")))
		assert.Equal(t, head, fake.applied["p2"])
		assert.NotEqual(t, head, fake.applied["p1"])
		assert.NotEmpty(t, fake.applied["p1"])

		log := gittest.RunGit(t, workDir, nil, "log", "--format=%s")
		assert.Contains(t, log, "proposal: apply rule one.md")
		assert.Contains(t, log, "proposal: apply rule two.md")

		content, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("one.md"))))
		require.NoError(t, err)
		assert.Equal(t, "one\n", string(content))
	})

	t.Run("an applied note is dated now", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		target := layout.Note("alpha-project", "a.md")
		seedStore(t, workDir, map[string]string{target: "---\nname: a\nupdated: 2026-01-02T10:00:00.000Z\n---\nold\n"})
		content := "---\nname: a\nupdated: 2026-01-02T10:00:00.000Z\n---\nnew\n"
		fake.claims = []pipeline.Proposal{{ID: "p1", Kind: pipeline.KindRule, Name: "a.md", Files: []pipeline.File{{TargetPath: target, Content: content}}}}
		before := time.Now().Truncate(time.Millisecond)

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})

		require.NoError(t, err)
		doc, err := frontmatter.Parse([]byte(readStore(t, workDir, target)))
		require.NoError(t, err)
		assert.WithinRange(t, doc.Updated, before, time.Now())
		assert.Equal(t, "new\n", doc.Body)
	})

	t.Run("an applied new note is dated now", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		target := layout.Note("alpha-project", "a.md")
		fake.claims = []pipeline.Proposal{{ID: "p1", Kind: pipeline.KindRule, Name: "a.md", Files: []pipeline.File{{TargetPath: target, Content: "---\nname: a\n---\nnew\n"}}}}
		before := time.Now().Truncate(time.Millisecond)

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})

		require.NoError(t, err)
		doc, err := frontmatter.Parse([]byte(readStore(t, workDir, target)))
		require.NoError(t, err)
		assert.WithinRange(t, doc.Updated, before, time.Now())
	})

	t.Run("an applied note ignores a date the proposal changed", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		target := layout.Note("alpha-project", "a.md")
		seedStore(t, workDir, map[string]string{target: "---\nname: a\nupdated: 2026-01-02T10:00:00.000Z\n---\nold\n"})
		content := "---\nname: a\nupdated: 2025-05-05T05:05:05.000Z\n---\nnew\n"
		fake.claims = []pipeline.Proposal{{ID: "p1", Kind: pipeline.KindRule, Name: "a.md", Files: []pipeline.File{{TargetPath: target, Content: content}}}}
		before := time.Now().Truncate(time.Millisecond)

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})

		require.NoError(t, err)
		doc, err := frontmatter.Parse([]byte(readStore(t, workDir, target)))
		require.NoError(t, err)
		assert.WithinRange(t, doc.Updated, before, time.Now())
		assert.Equal(t, "new\n", doc.Body)
	})

	t.Run("reason becomes the commit body wrapped at 72 columns", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		with := ruleProposal("p1", "one.md", "one\n")
		with.Reason = strings.Repeat("alpha beta gamma ", 10)
		without := ruleProposal("p2", "two.md", "two\n")
		fake.claims = []pipeline.Proposal{with, without}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "proposal: apply rule two.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%B", "HEAD")))

		assert.Equal(t, "proposal: apply rule one.md", strings.TrimSpace(gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%s", "HEAD~1")))
		body := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "log", "-1", "--format=%b", "HEAD~1"))
		assert.Equal(t, strings.Join(strings.Fields(with.Reason), " "), strings.Join(strings.Fields(body), " "))
		for _, line := range strings.Split(body, "\n") {
			assert.LessOrEqual(t, len(line), 72)
		}
		assert.Greater(t, len(strings.Split(body, "\n")), 1)
	})

	t.Run("failing proposal is marked failed and next one still applied", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		bare, workDir, lock := newWorkRepo(t)
		bad := ruleProposal("bad", "bad.md", "token ghp_abcdefghijklmnopqrstuvwxyz0123456789\n")
		fake.claims = []pipeline.Proposal{bad, ruleProposal("good", "good.md", "ok\n")}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"good"}, result.Applied)
		assert.Equal(t, []string{"bad"}, result.Failed)
		require.Len(t, result.AppliedProposals, 1)
		assert.Equal(t, "good", result.AppliedProposals[0].ID)
		assert.Contains(t, fake.failed, "bad")
		assert.Contains(t, fake.applied, "good")

		head := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))
		assert.Equal(t, head, strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main")))

		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.Rule("bad.md"))))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("proposal with a hidden character is marked failed and writes nothing", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{ruleProposal("bad", "bad.md", "a\u200Bb\n")}
		before := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})

		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"bad"}, result.Failed)
		assert.Contains(t, fake.failed["bad"], "hidden character")
		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")))
		assert.NoFileExists(t, filepath.Join(workDir, filepath.FromSlash(layout.Rule("bad.md"))))
	})

	t.Run("push failure marks every committed proposal failed and returns error", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		bare, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{ruleProposal("p1", "one.md", "one\n"), ruleProposal("p2", "two.md", "two\n")}
		require.NoError(t, os.Rename(bare, bare+".gone"))

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.Error(t, err)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.AppliedProposals)
		assert.Equal(t, []string{"p1", "p2"}, result.Failed)
		assert.Empty(t, fake.applied)
		assert.Contains(t, fake.failed["p1"], "push failed")
		assert.Contains(t, fake.failed["p2"], "push failed")
	})

	t.Run("mark applied happens only after the remote has the commit", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		bare, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{ruleProposal("p1", "one.md", "one\n")}
		remoteAtMark := ""
		var revParseErr error
		fake.onApplied = func(string) {
			out, err := exec.Command("git", "-C", bare, "rev-parse", "main").Output()
			revParseErr = err
			remoteAtMark = strings.TrimSpace(string(out))
		}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		require.NoError(t, revParseErr)
		assert.Equal(t, fake.applied["p1"], remoteAtMark)
	})

	t.Run("write and commit wait for the canonical lock", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{ruleProposal("p1", "one.md", "one\n")}

		held, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
		require.NoError(t, err)
		defer func() {
			require.NoError(t, held.Close())
		}()
		require.NoError(t, syscall.Flock(int(held.Fd()), syscall.LOCK_EX))

		done := make(chan error, 1)
		go func() {
			_, applyErr := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
			done <- applyErr
		}()

		select {
		case doneErr := <-done:
			t.Fatalf("apply finished while the lock was held: %v", doneErr)
		case <-time.After(500 * time.Millisecond):
		}
		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.Rule("one.md"))))
		assert.True(t, os.IsNotExist(statErr))

		require.NoError(t, syscall.Flock(int(held.Fd()), syscall.LOCK_UN))

		select {
		case applyErr := <-done:
			require.NoError(t, applyErr)
		case <-time.After(15 * time.Second):
			t.Fatal("apply did not finish after the lock was released")
		}
	})

	t.Run("nothing to claim does not push", func(t *testing.T) {
		_, c := newFakePipeline(t)
		bare, workDir, lock := newWorkRepo(t)
		before := strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main"))

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.Failed)
		assert.NotNil(t, result.AppliedProposals)
		assert.Empty(t, result.AppliedProposals)
		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, bare, nil, "rev-parse", "main")))
	})

	t.Run("path traversal target is marked failed", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		evil := pipeline.Proposal{
			ID:    "evil",
			Kind:  pipeline.KindRule,
			Name:  "passwd",
			Files: []pipeline.File{{TargetPath: layout.RulesDir() + "/../../etc/passwd", Content: "x"}},
		}
		fake.claims = []pipeline.Proposal{evil}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"evil"}, result.Failed)
		assert.Contains(t, fake.failed["evil"], "unsafe")
	})

	t.Run("proposal without files is marked failed", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{{ID: "empty", Kind: pipeline.KindRule, Name: "x.md"}}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"empty"}, result.Failed)
	})

	t.Run("base checks against the current target", func(t *testing.T) {
		target := layout.Rule("one.md")
		absent := pipeline.BaseAbsent
		unchanged := pipeline.ContentSHA256([]byte("old\n"))
		stale := pipeline.ContentSHA256([]byte("older\n"))
		cases := []struct {
			name     string
			existing *string
			base     *string
			applied  bool
		}{
			{"unchanged target applies", strPtr("old\n"), &unchanged, true},
			{"changed target fails", strPtr("old\n"), &stale, false},
			{"absent base with existing file fails", strPtr("old\n"), &absent, false},
			{"absent base without file applies", nil, &absent, true},
			{"hash base without file fails", nil, &unchanged, false},
			{"nil base applies", strPtr("old\n"), nil, true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				fake, c := newFakePipeline(t)
				_, workDir, lock := newWorkRepo(t)
				dest := filepath.Join(workDir, filepath.FromSlash(target))
				if tc.existing != nil {
					require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0o750))
					require.NoError(t, os.WriteFile(dest, []byte(*tc.existing), 0o600))
				}
				proposal := ruleProposal("p1", "one.md", "new\n")
				proposal.Files[0].BaseSHA256 = tc.base
				fake.claims = []pipeline.Proposal{proposal}

				result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
				if tc.applied {
					require.NoError(t, err)
					assert.Equal(t, []string{"p1"}, result.Applied)
					got, readErr := os.ReadFile(dest)
					require.NoError(t, readErr)
					assert.Equal(t, "new\n", string(got))
					return
				}
				require.ErrorIs(t, err, ErrProposalsFailed)
				assert.Equal(t, []string{"p1"}, result.Failed)
				assert.Equal(t, "target changed since the proposal was written: "+target, fake.failed["p1"])
				got, readErr := os.ReadFile(dest)
				if tc.existing == nil {
					assert.True(t, os.IsNotExist(readErr))
					return
				}
				require.NoError(t, readErr)
				assert.Equal(t, *tc.existing, string(got))
			})
		}
	})

	t.Run("writes one skill and deletes another in one commit", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		gone := filepath.Join(workDir, filepath.FromSlash(layout.Skill("b")))
		require.NoError(t, os.MkdirAll(filepath.Dir(gone), 0o750))
		require.NoError(t, os.WriteFile(gone, []byte("old\n"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "add b")
		base := pipeline.ContentSHA256([]byte("old\n"))
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindSkill,
			Name: "a",
			Files: []pipeline.File{
				{TargetPath: layout.Skill("a"), Content: "new\n"},
				{TargetPath: layout.Skill("b"), BaseSHA256: &base, Delete: true},
			},
		}}
		before := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Applied)

		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD~1")))
		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Contains(t, changed, "A\t"+layout.Skill("a"))
		assert.Contains(t, changed, "D\t"+layout.Skill("b"))
		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.SkillDir("b"))))
		assert.True(t, os.IsNotExist(statErr))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("deletion of a changed file is refused and nothing is written", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		gone := filepath.Join(workDir, filepath.FromSlash(layout.Skill("b")))
		require.NoError(t, os.MkdirAll(filepath.Dir(gone), 0o750))
		require.NoError(t, os.WriteFile(gone, []byte("changed\n"), 0o600))
		base := pipeline.ContentSHA256([]byte("old\n"))
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindSkill,
			Name: "a",
			Files: []pipeline.File{
				{TargetPath: layout.Skill("a"), Content: "new\n"},
				{TargetPath: layout.Skill("b"), BaseSHA256: &base, Delete: true},
			},
		}}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"p1"}, result.Failed)
		assert.Equal(t, "target changed since the proposal was written: "+layout.Skill("b"), fake.failed["p1"])
		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.SkillDir("a"))))
		assert.True(t, os.IsNotExist(statErr))
		kept, readErr := os.ReadFile(gone)
		require.NoError(t, readErr)
		assert.Equal(t, "changed\n", string(kept))
	})

	t.Run("changed target writes no file of the proposal and the next proposal applies", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		changed := pipeline.ContentSHA256([]byte("was\n"))
		require.NoError(t, os.MkdirAll(filepath.Join(workDir, filepath.FromSlash(layout.RulesDir())), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, filepath.FromSlash(layout.Rule("b.md"))), []byte("now\n"), 0o600))
		multi := pipeline.Proposal{
			ID:   "multi",
			Kind: pipeline.KindRule,
			Name: "a.md",
			Files: []pipeline.File{
				{TargetPath: layout.Rule("a.md"), Content: "a\n"},
				{TargetPath: layout.Rule("b.md"), Content: "b\n", BaseSHA256: &changed},
			},
		}
		fake.claims = []pipeline.Proposal{multi, ruleProposal("good", "good.md", "ok\n")}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"good"}, result.Applied)
		assert.Equal(t, []string{"multi"}, result.Failed)
		assert.Equal(t, "target changed since the proposal was written: "+layout.Rule("b.md"), fake.failed["multi"])
		_, statErr := os.Stat(filepath.Join(workDir, filepath.FromSlash(layout.Rule("a.md"))))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("a rule and an agent are committed together", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindRule,
			Name: "go.md",
			Files: []pipeline.File{
				{TargetPath: layout.Rule("go.md"), Content: "rule\n"},
				{TargetPath: layout.Agent("impl.md"), Content: "agent\n"},
			},
		}}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Applied)

		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Contains(t, changed, "A\t"+layout.Rule("go.md"))
		assert.Contains(t, changed, "A\t"+layout.Agent("impl.md"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("two new skills are committed together", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindSkill,
			Name: "a",
			Files: []pipeline.File{
				{TargetPath: layout.Skill("a"), Content: "one\n"},
				{TargetPath: layout.Skill("b"), Content: "two\n"},
			},
		}}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Applied)

		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Contains(t, changed, "A\t"+layout.Skill("a"))
		assert.Contains(t, changed, "A\t"+layout.Skill("b"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("deleting the last file of a skill directory is committed", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		gone := filepath.Join(workDir, filepath.FromSlash(layout.Skill("b")))
		require.NoError(t, os.MkdirAll(filepath.Dir(gone), 0o750))
		require.NoError(t, os.WriteFile(gone, []byte("old\n"), 0o600))
		gittest.RunGit(t, workDir, nil, "add", "-A")
		gittest.RunGit(t, workDir, nil, "commit", "-m", "add b")
		base := pipeline.ContentSHA256([]byte("old\n"))
		fake.claims = []pipeline.Proposal{{
			ID:    "p1",
			Kind:  pipeline.KindSkill,
			Name:  "b",
			Files: []pipeline.File{{TargetPath: layout.Skill("b"), BaseSHA256: &base, Delete: true}},
		}}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Applied)

		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Contains(t, changed, "D\t"+layout.Skill("b"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})
	t.Run("merging two skills retargets links in a note and a rule in the same commit", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Skill("alpha-deploy"):             "alpha\n",
			layout.Skill("alpha-release"):            "release\n",
			layout.Note("alpha-project", "setup.md"): "see [[alpha-release]]\n",
			layout.Rule("go.md"):                     "use [[alpha-release]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindSkill,
			Name: "alpha-deploy",
			Files: []pipeline.File{
				{TargetPath: layout.Skill("alpha-deploy"), Content: "merged\n"},
				{TargetPath: layout.Skill("alpha-release"), Delete: true},
			},
		}}
		before := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see [[alpha-deploy]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		assert.Equal(t, "use [[alpha-deploy]]\n", readStore(t, workDir, layout.Rule("go.md")))
		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD~1")))
		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Contains(t, changed, "M\t"+layout.Note("alpha-project", "setup.md"))
		assert.Contains(t, changed, "M\t"+layout.Rule("go.md"))
		assert.Contains(t, changed, "D\t"+layout.Skill("alpha-release"))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("a failed commit leaves no link edits for the next proposal", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Skill("a1"):                       "a one\n",
			layout.Skill("a2"):                       "a two\n",
			layout.Skill("b1"):                       "b one\n",
			layout.Skill("b2"):                       "b two\n",
			layout.Note("alpha-project", "setup.md"): "see [[a2]] and [[b2]]\n",
		})
		hook := "#!/bin/sh\nif git diff --cached --name-only | grep -q '" + layout.SkillDir("a1") + "/'; then exit 1; fi\n"
		require.NoError(t, os.WriteFile(filepath.Join(workDir, ".git", "hooks", "pre-commit"), []byte(hook), 0o700))
		merge := func(id, kept, removed string) pipeline.Proposal {
			return pipeline.Proposal{ID: id, Kind: pipeline.KindSkill, Name: kept, Files: []pipeline.File{
				{TargetPath: layout.Skill(kept), Content: "merged\n"},
				{TargetPath: layout.Skill(removed), Delete: true},
			}}
		}
		fake.claims = []pipeline.Proposal{merge("p1", "a1", "a2"), merge("p2", "b1", "b2")}

		result, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})

		require.ErrorIs(t, err, ErrProposalsFailed)
		assert.Equal(t, []string{"p1"}, result.Failed)
		assert.Equal(t, []string{"p2"}, result.Applied)
		assert.Equal(t, "see [[a2]] and [[b1]]\n", gittest.RunGit(t, workDir, nil, "show", "HEAD:"+layout.Note("alpha-project", "setup.md")))
		assert.Equal(t, "a two\n", gittest.RunGit(t, workDir, nil, "show", "HEAD:"+layout.Skill("a2")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("renaming a rule retargets links", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Rule("alpha-old.md"):              "rule\n",
			layout.Note("alpha-project", "setup.md"): "see [[alpha-old]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindRule,
			Name: "alpha-new.md",
			Files: []pipeline.File{
				{TargetPath: layout.Rule("alpha-new.md"), Content: "rule\n"},
				{TargetPath: layout.Rule("alpha-old.md"), Delete: true},
			},
		}}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see [[alpha-new]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("retiring a skill turns links into plain text", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Skill("alpha-release"):            "release\n",
			layout.Note("alpha-project", "setup.md"): "see [[alpha-release]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:    "p1",
			Kind:  pipeline.KindSkill,
			Name:  "alpha-release",
			Files: []pipeline.File{{TargetPath: layout.Skill("alpha-release"), Delete: true}},
		}}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see alpha-release\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("splitting a skill leaves links untouched", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Skill("alpha-release"):            "release\n",
			layout.Note("alpha-project", "setup.md"): "see [[alpha-release]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:   "p1",
			Kind: pipeline.KindSkill,
			Name: "alpha-build",
			Files: []pipeline.File{
				{TargetPath: layout.Skill("alpha-build"), Content: "build\n"},
				{TargetPath: layout.Skill("alpha-publish"), Content: "publish\n"},
				{TargetPath: layout.Skill("alpha-release"), Delete: true},
			},
		}}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see [[alpha-release]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
	})

	t.Run("deleting a file that does not exist changes no links", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Note("alpha-project", "setup.md"): "see [[alpha-release]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:    "p1",
			Kind:  pipeline.KindSkill,
			Name:  "alpha-release",
			Files: []pipeline.File{{TargetPath: layout.Skill("alpha-release"), Delete: true}},
		}}
		before := strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD"))

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see [[alpha-release]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "rev-parse", "HEAD")))
		assert.Empty(t, strings.TrimSpace(gittest.RunGit(t, workDir, nil, "status", "--porcelain")))
	})

	t.Run("a proposal without deletions changes no links", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Note("alpha-project", "setup.md"): "see [[alpha-missing]]\n",
		})
		fake.claims = []pipeline.Proposal{ruleProposal("p1", "go.md", "rule\n")}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)

		assert.Equal(t, "see [[alpha-missing]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		changed := gittest.RunGit(t, workDir, nil, "diff-tree", "--no-commit-id", "--name-status", "-r", "HEAD")
		assert.Equal(t, "A\t"+layout.Rule("go.md"), strings.TrimSpace(changed))
	})

	t.Run("reverting the commit restores the links", func(t *testing.T) {
		fake, c := newFakePipeline(t)
		_, workDir, lock := newWorkRepo(t)
		seedStore(t, workDir, map[string]string{
			layout.Skill("alpha-release"):            "release\n",
			layout.Note("alpha-project", "setup.md"): "see [[alpha-release]]\n",
		})
		fake.claims = []pipeline.Proposal{{
			ID:    "p1",
			Kind:  pipeline.KindSkill,
			Name:  "alpha-release",
			Files: []pipeline.File{{TargetPath: layout.Skill("alpha-release"), Delete: true}},
		}}

		_, err := ApplyApproved(t.Context(), c, ApplyApprovedOptions{WorkDir: workDir, Lock: lock, Worker: "w1"})
		require.NoError(t, err)
		gittest.RunGit(t, workDir, nil, "revert", "--no-edit", "HEAD")

		assert.Equal(t, "see [[alpha-release]]\n", readStore(t, workDir, layout.Note("alpha-project", "setup.md")))
		assert.Equal(t, "release\n", readStore(t, workDir, layout.Skill("alpha-release")))
	})
}

func strPtr(v string) *string {
	return &v
}
