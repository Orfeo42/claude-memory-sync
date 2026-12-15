package storemigrate_test

import (
	"context"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/tooladapter/supported"
)

const (
	oldRuleContent    = "---\npaths: \"**/*.go\"\n---\nGo rule\n"
	storeRuleContent  = "stored rule\n"
	storeNoteContent  = "stored note\n"
	storeInstrContent = "stored instructions\n"
	oldNoteContent    = "---\nname: note-a\nmetadata:\n  type: feedback\n---\nBody\n"
	oldSkillContent   = "---\nname: deploy\ndescription: Deploy\n---\nSteps\n"
	oldHelperContent  = "echo deploy\n"
	newRuleContent    = "---\napplies_to: \"**/*.go\"\n---\nGo rule\n"
	rejectionText     = "not wanted"
	proposalID        = "p1"
)

func storeWith(t *testing.T, files map[string]string) storemigrate.ProposalOptions {
	t.Helper()

	reposDir := filepath.Join(t.TempDir(), "repos")
	gittest.InitBareRepo(t, gitserver.CanonicalDir(reposDir))
	gittest.CommitFiles(t, gitserver.CanonicalDir(reposDir), files, "seed", time.Now())
	return storemigrate.ProposalOptions{ReposDir: reposDir, Converter: machinestore.New(supported.Registry())}
}

func baseOf(content string) *string {
	sha := pipeline.ContentSHA256([]byte(content))
	return &sha
}

func absentBase() *string {
	absent := pipeline.BaseAbsent
	return &absent
}

func storeWithAll(t *testing.T) storemigrate.ProposalOptions {
	t.Helper()

	return storeWith(t, map[string]string{
		layout.Rule("go.md"):                  storeRuleContent,
		layout.Note("alpha-project", "a.md"):  storeNoteContent,
		layout.Instructions():                 storeInstrContent,
		layout.Skill("deploy"):                oldSkillContent,
		layout.SkillFile("deploy", "old.sh"):  "old\n",
		layout.Rule("other.md"):               storeRuleContent,
		layout.Note("alpha-project", "b.md"):  storeNoteContent,
		layout.Agent("reviewer.md"):           storeRuleContent,
		layout.Note("alpha-project", "c.md"):  storeNoteContent,
		layout.PlainFile("scripts", "run.sh"): "echo\n",
	})
}

func proposalStore(proposals ...pipeline.Proposal) *storemigrate.MockProposalStore {
	return &storemigrate.MockProposalStore{
		ListFunc: func(_ context.Context, params client.ListParams) ([]pipeline.Proposal, error) {
			listed := []pipeline.Proposal{}
			for _, p := range proposals {
				if p.Status == *params.Status {
					listed = append(listed, p)
				}
			}
			return listed, nil
		},
		RelayoutFunc: func(_ context.Context, id string, _ client.RelayoutRequest) (pipeline.Proposal, error) {
			return pipeline.Proposal{ID: id}, nil
		},
		MarkExpiredFunc: func(_ context.Context, id, _, _ string) (pipeline.Proposal, error) {
			return pipeline.Proposal{ID: id}, nil
		},
		RejectionsFunc: func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
			return []pipeline.Rejection{}, nil
		},
		AddRejectionFunc: func(_ context.Context, _ client.AddRejectionRequest) error {
			return nil
		},
	}
}

func legacyProposal(status pipeline.Status, files ...pipeline.File) pipeline.Proposal {
	return pipeline.Proposal{ID: proposalID, Status: status, Files: files}
}

func TestMigrateProposals(t *testing.T) {
	ctx := t.Context()
	oldRule := path.Join(machinelayout.RulesDir(), "go.md")
	oldSkill := path.Join(machinelayout.SkillsDir(), "deploy", machinelayout.SkillFileName())
	oldHelper := path.Join(machinelayout.SkillsDir(), "deploy", "helper.sh")

	t.Run("rule paths become applies_to and the base is rebased on the store head", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: oldRule, Content: oldRuleContent, BaseSHA256: baseOf("old stored rule\n"), Note: "why"}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
		assert.Empty(t, result.Expired)
		call := store.RelayoutCalls()[0]
		assert.Equal(t, "p1", call.ID)
		assert.Equal(t, []pipeline.File{{TargetPath: layout.Rule("go.md"), Content: newRuleContent, BaseSHA256: baseOf(storeRuleContent), Note: "why"}}, call.Req.Files)
	})

	t.Run("note metadata becomes type and an absent base stays absent", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: machinelayout.Note("alpha-project", "new.md"), Content: oldNoteContent, BaseSHA256: absentBase()}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
		file := store.RelayoutCalls()[0].Req.Files[0]
		assert.Equal(t, layout.Note("alpha-project", "new.md"), file.TargetPath)
		assert.Contains(t, file.Content, "\ntype: feedback\n")
		assert.Equal(t, absentBase(), file.BaseSHA256)
	})

	t.Run("a skill converts together with its extra file", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: oldSkill, Content: oldSkillContent, BaseSHA256: baseOf("x")},
			pipeline.File{TargetPath: oldHelper, Content: oldHelperContent, BaseSHA256: absentBase()}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
		files := store.RelayoutCalls()[0].Req.Files
		require.Len(t, files, 2)
		assert.Equal(t, layout.Skill("deploy"), files[0].TargetPath)
		assert.Equal(t, layout.SkillFile("deploy", "helper.sh"), files[1].TargetPath)
		assert.Equal(t, oldHelperContent, files[1].Content)
	})

	t.Run("the instructions file moves to the new path", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: machinelayout.Instructions(), Content: "new text\n", BaseSHA256: baseOf("x")}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
		assert.Equal(t, []pipeline.File{{TargetPath: layout.Instructions(), Content: "new text\n", BaseSHA256: baseOf(storeInstrContent)}}, store.RelayoutCalls()[0].Req.Files)
	})

	t.Run("a deletion keeps no content and gets the head base", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: path.Join(machinelayout.RulesDir(), "other.md"), Delete: true, BaseSHA256: baseOf("x")}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
		assert.Equal(t, []pipeline.File{{TargetPath: layout.Rule("other.md"), Delete: true, BaseSHA256: baseOf(storeRuleContent)}}, store.RelayoutCalls()[0].Req.Files)
	})

	t.Run("one unplaceable file expires the proposal and writes nothing", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: oldRule, Content: oldRuleContent, BaseSHA256: absentBase()},
			pipeline.File{TargetPath: path.Join(machinelayout.SharedDir(), "commands", "x.md"), Content: "c", BaseSHA256: absentBase()}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Empty(t, result.Converted)
		assert.Equal(t, []string{"p1"}, result.Expired)
		assert.Empty(t, store.RelayoutCalls())
		require.Len(t, store.MarkExpiredCalls(), 1)
		assert.NotEmpty(t, store.MarkExpiredCalls()[0].Note)
	})

	t.Run("a missing base file expires the proposal", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: path.Join(machinelayout.RulesDir(), "gone.md"), Content: oldRuleContent, BaseSHA256: baseOf("x")}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Expired)
		assert.Empty(t, store.RelayoutCalls())
	})

	t.Run("a proposal the service refuses to move is expired", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: oldRule, Content: oldRuleContent, BaseSHA256: absentBase()}))
		store.RelayoutFunc = func(_ context.Context, _ string, _ client.RelayoutRequest) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, domain.Error(domain.ErrConflict, "held")
		}

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Expired)
	})

	t.Run("an approved proposal that cannot be moved is left alone", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusApproved,
			pipeline.File{TargetPath: path.Join(machinelayout.SharedDir(), "commands", "x.md"), Content: "c", BaseSHA256: absentBase()}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Empty(t, result.Converted)
		assert.Empty(t, result.Expired)
		assert.Empty(t, store.MarkExpiredCalls())
	})

	t.Run("an approved proposal is converted", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusApproved,
			pipeline.File{TargetPath: oldRule, Content: oldRuleContent, BaseSHA256: absentBase()}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Equal(t, []string{"p1"}, result.Converted)
	})

	t.Run("a proposal already in the new layout is skipped", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: layout.Rule("go.md"), Content: newRuleContent, BaseSHA256: baseOf(storeRuleContent)}))

		result, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Empty(t, result.Converted)
		assert.Empty(t, result.Expired)
		assert.Empty(t, store.RelayoutCalls())
		assert.Empty(t, store.MarkExpiredCalls())
	})

	t.Run("a relayout failure other than validation or conflict is returned", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: oldRule, Content: oldRuleContent, BaseSHA256: absentBase()}))
		store.RelayoutFunc = func(_ context.Context, _ string, _ client.RelayoutRequest) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, domain.Error(domain.ErrUpstream, "down")
		}

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Empty(t, store.MarkExpiredCalls())
	})

	t.Run("a list failure is returned", func(t *testing.T) {
		store := proposalStore()
		store.ListFunc = func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("the second run finds the converted proposal in the new layout and does nothing", func(t *testing.T) {
		store := proposalStore(legacyProposal(pipeline.StatusPending,
			pipeline.File{TargetPath: layout.Rule("go.md"), Content: newRuleContent, BaseSHA256: baseOf(storeRuleContent)}))
		opts := storeWithAll(t)

		first, err := storemigrate.MigrateProposals(ctx, store, opts)
		require.NoError(t, err)
		second, err := storemigrate.MigrateProposals(ctx, store, opts)
		require.NoError(t, err)

		assert.Equal(t, first, second)
		assert.Empty(t, store.RelayoutCalls())
	})
}

func TestMigrateProposalsRejections(t *testing.T) {
	ctx := t.Context()
	oldName := path.Base(machinelayout.Instructions())
	newName := path.Base(layout.Instructions())
	reason := rejectionText

	t.Run("a rejection under the old instructions name is copied once", func(t *testing.T) {
		store := proposalStore()
		store.RejectionsFunc = func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
			return []pipeline.Rejection{{Kind: pipeline.KindGlobal, Name: oldName, Reason: &reason}}, nil
		}

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		require.Len(t, store.AddRejectionCalls(), 1)
		added := store.AddRejectionCalls()[0].Req
		assert.Equal(t, pipeline.KindGlobal, added.Kind)
		assert.Equal(t, newName, added.Name)
		assert.Equal(t, &reason, added.Reason)
	})

	t.Run("a rejection already stored under the new name is not copied", func(t *testing.T) {
		store := proposalStore()
		store.RejectionsFunc = func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
			return []pipeline.Rejection{{Kind: pipeline.KindGlobal, Name: oldName}, {Kind: pipeline.KindGlobal, Name: newName}}, nil
		}

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Empty(t, store.AddRejectionCalls())
	})

	t.Run("no rejection under the old name copies nothing", func(t *testing.T) {
		store := proposalStore()

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.NoError(t, err)
		assert.Empty(t, store.AddRejectionCalls())
	})

	t.Run("a rejections failure is returned", func(t *testing.T) {
		store := proposalStore()
		store.RejectionsFunc = func(_ context.Context, _ *pipeline.Kind) ([]pipeline.Rejection, error) {
			return nil, domain.Error(domain.ErrUpstream, "down")
		}

		_, err := storemigrate.MigrateProposals(ctx, store, storeWithAll(t))

		require.ErrorIs(t, err, domain.ErrUpstream)
	})
}
