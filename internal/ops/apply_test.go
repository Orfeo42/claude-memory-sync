package ops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
)

const validEntry = "---\n" +
	"name: foo\n" +
	"description: a test entry\n" +
	"type: fact\n" +
	"---\n" +
	"body\n"

func reservesNothing(string) bool {
	return false
}

func TestApply(t *testing.T) {
	t.Run("valid file op is applied", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===FILE: foo.md===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: false, ProposalsDir: ""}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"foo.md"}, result.Applied)
		assert.Empty(t, result.Rejected)

		content, err := os.ReadFile(filepath.Join(memoryDir, "foo.md"))
		require.NoError(t, err)
		assert.Contains(t, string(content), "body")
	})

	t.Run("missing memory dir is created", func(t *testing.T) {
		memoryDir := filepath.Join(t.TempDir(), filepath.FromSlash(layout.NotesDir("new")))

		input := "===FILE: foo.md===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: false, ProposalsDir: ""}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"foo.md"}, result.Applied)

		_, err = os.Stat(filepath.Join(memoryDir, "foo.md"))
		require.NoError(t, err)
	})

	t.Run("reserved file name is held", func(t *testing.T) {
		memoryDir := t.TempDir()
		reservesFile := func(file string) bool { return file == "reserved-file.md" }

		input := "===FILE: reserved-file.md===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesFile, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.Rejected)
		require.Len(t, result.Held, 1)
		assert.Equal(t, guardrails.ErrReservedFilename.Error(), result.Held[0].Reason)
		assert.NoFileExists(t, filepath.Join(memoryDir, "reserved-file.md"))
	})

	t.Run("missing frontmatter is repaired", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===FILE: bad.md===\nno frontmatter here\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"bad.md"}, result.Applied)
		assert.Empty(t, result.Held)
	})

	t.Run("note without type is applied as unknown and listed as repaired", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===FILE: foo.md===\n---\nname: foo\ndescription: d\n---\nbody\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"foo.md"}, result.Applied)
		assert.Equal(t, []RepairedOp{{Name: "foo.md", Fixes: []string{"type_unknown"}}}, result.Repaired)

		content, err := os.ReadFile(filepath.Join(memoryDir, "foo.md"))
		require.NoError(t, err)
		assert.Contains(t, string(content), "type: unknown")
	})

	t.Run("hidden character content is applied cleaned", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===FILE: hidden.md===\n" + strings.Replace(validEntry, "body", "bo\u202edy", 1) + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"hidden.md"}, result.Applied)
		assert.Equal(t, []RepairedOp{{Name: "hidden.md", Fixes: []string{guardrails.FixHiddenText}}}, result.Repaired)

		content, err := os.ReadFile(filepath.Join(memoryDir, "hidden.md"))
		require.NoError(t, err)
		assert.NoError(t, guardrails.ScanHidden(content))
	})

	t.Run("write failure returns an error and holds nothing", func(t *testing.T) {
		memoryDir := t.TempDir()
		require.NoError(t, os.Symlink(filepath.Join(memoryDir, "missing", "foo.md"), filepath.Join(memoryDir, "foo.md")))

		input := "===FILE: foo.md===\n" + validEntry + "===END===\n"

		_, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.Error(t, err)
		assert.ErrorContains(t, err, "write memory file failed")
	})

	t.Run("malformed frontmatter is held and not written", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===FILE: bad.md===\n---\nname: [unclosed\n---\nbody\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.Rejected)
		require.Len(t, result.Held, 1)
		assert.Equal(t, "bad.md", result.Held[0].Name)
		assert.NoFileExists(t, filepath.Join(memoryDir, "bad.md"))
	})

	t.Run("delete without allow-delete is rejected", func(t *testing.T) {
		memoryDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(memoryDir, "foo.md"), []byte(validEntry), 0o600))

		input := "===DELETE: foo.md===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: false, ProposalsDir: ""}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.Deleted)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "deletes not allowed", result.Rejected[0].Reason)

		_, statErr := os.Stat(filepath.Join(memoryDir, "foo.md"))
		assert.NoError(t, statErr)
	})

	t.Run("delete with allow-delete removes entry", func(t *testing.T) {
		memoryDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(memoryDir, "foo.md"), []byte(validEntry), 0o600))

		input := "===DELETE: foo.md===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: true, ProposalsDir: ""}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"foo.md"}, result.Deleted)
		assert.Empty(t, result.Rejected)

		_, statErr := os.Stat(filepath.Join(memoryDir, "foo.md"))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("delete of missing entry is rejected", func(t *testing.T) {
		memoryDir := t.TempDir()

		input := "===DELETE: missing.md===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: true, ProposalsDir: ""}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.Deleted)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, "no such entry", result.Rejected[0].Reason)
	})

	t.Run("proposal is flattened with sidecar path file", func(t *testing.T) {
		memoryDir := t.TempDir()
		proposalsDir := t.TempDir()

		flattened := strings.ReplaceAll(layout.Rule("new-rule.md"), "/", "__")
		input := "===PROPOSAL: " + layout.Rule("new-rule.md") + "===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: false, ProposalsDir: proposalsDir}, strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, result.Proposals, 1)
		assert.Equal(t, flattened, result.Proposals[0])

		content, err := os.ReadFile(filepath.Join(proposalsDir, flattened))
		require.NoError(t, err)
		assert.Contains(t, string(content), "body")

		sidecar, err := os.ReadFile(filepath.Join(proposalsDir, flattened+".path"))
		require.NoError(t, err)
		assert.Equal(t, layout.Rule("new-rule.md"), string(sidecar))
	})

	t.Run("nothing marker yields empty result", func(t *testing.T) {
		memoryDir := t.TempDir()

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, AllowDelete: false, ProposalsDir: ""}, strings.NewReader("NOTHING\n"))
		require.NoError(t, err)
		assert.True(t, result.Nothing)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.Deleted)
		assert.Empty(t, result.Proposals)
		assert.Empty(t, result.Rejected)
	})

	t.Run("held file name keeps its sources", func(t *testing.T) {
		input := "===FILE: v1.2-note.md FROM: a.md, b.md===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir()}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.Applied)
		require.Len(t, result.Held, 1)
		assert.Equal(t, "v1.2-note.md", result.Held[0].Name)
		assert.Equal(t, []string{"a.md", "b.md"}, result.Held[0].Sources)
	})

	t.Run("held frontmatter keeps its sources", func(t *testing.T) {
		input := "===FILE: bad.md FROM: a.md===\n---\nname: [unclosed\n---\nbody\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir()}, strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, result.Held, 1)
		assert.Equal(t, []string{"a.md"}, result.Held[0].Sources)
	})

	t.Run("file op with sources is applied", func(t *testing.T) {
		input := "===FILE: foo.md FROM: a.md===\n" + validEntry + "===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir()}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"foo.md"}, result.Applied)
		assert.Empty(t, result.Held)
		assert.Empty(t, result.Rejected)
	})

	t.Run("rejected op without sources has no sources key in JSON", func(t *testing.T) {
		payload, err := json.Marshal(RejectedOp{Name: "r.md", Reason: "nope"})

		require.NoError(t, err)
		assert.JSONEq(t, `{"name":"r.md","reason":"nope"}`, string(payload))
	})

	apply := func(t *testing.T, input string) ApplyResult {
		t.Helper()
		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir()}, strings.NewReader(input))
		require.NoError(t, err)
		return result
	}

	t.Run("the last write of a name wins", func(t *testing.T) {
		input := "===FILE: foo.md FROM: a.md===\n" + validEntry + "===END===\n" +
			"===FILE: bar.md FROM: c.md, d.md===\n" + validEntry + "===END===\n" +
			"===FILE: foo.md FROM: b.md===\n" + validEntry + "===END===\n"

		result := apply(t, input)

		assert.Equal(t, map[string][]string{"foo.md": {"b.md"}, "bar.md": {"c.md", "d.md"}}, result.AppliedSources)
	})

	t.Run("a held op is absent", func(t *testing.T) {
		result := apply(t, "===FILE: bad.md FROM: a.md===\n---\nname: [unclosed\n---\nbody\n===END===\n")

		require.Len(t, result.Held, 1)
		assert.NotNil(t, result.AppliedSources)
		assert.Empty(t, result.AppliedSources)
	})

	t.Run("no sources gives an empty list for the name", func(t *testing.T) {
		result := apply(t, "===FILE: foo.md===\n"+validEntry+"===END===\n")

		assert.Equal(t, map[string][]string{"foo.md": {}}, result.AppliedSources)
	})

	covered := func(t *testing.T, input string) (ApplyResult, string) {
		t.Helper()
		memoryDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(memoryDir, "keeper.md"), []byte(validEntry), 0o600))
		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir}, strings.NewReader(input))
		require.NoError(t, err)
		return result, memoryDir
	}

	t.Run("a covered candidate names the existing file and writes nothing", func(t *testing.T) {
		result, memoryDir := covered(t, "===COVERED: dup.md BY: Keeper.md===\n")

		assert.Equal(t, map[string][]string{"dup.md": {"keeper.md"}}, result.Covered)
		assert.Empty(t, result.Applied)
		assert.Empty(t, result.Rejected)
		assert.False(t, result.Nothing)
		assert.NoFileExists(t, filepath.Join(memoryDir, "dup.md"))
	})

	t.Run("a candidate covered by two entries keeps both in order", func(t *testing.T) {
		result, _ := covered(t, "===FILE: fresh.md===\n"+validEntry+"===END===\n===COVERED: dup.md BY: keeper.md===\n===COVERED: dup.md BY: fresh.md===\n")

		assert.Equal(t, map[string][]string{"dup.md": {"keeper.md", "fresh.md"}}, result.Covered)
	})

	t.Run("the same holder named twice is kept once", func(t *testing.T) {
		result, _ := covered(t, "===COVERED: dup.md BY: keeper.md===\n===COVERED: dup.md BY: Keeper.md===\n")

		assert.Equal(t, map[string][]string{"dup.md": {"keeper.md"}}, result.Covered)
	})

	t.Run("a candidate covered by an unknown entry is rejected", func(t *testing.T) {
		result, _ := covered(t, "===COVERED: dup.md BY: ghost.md===\n")

		assert.Empty(t, result.Covered)
		assert.Equal(t, []RejectedOp{{Name: "dup.md", Reason: reasonNoSuchEntry}}, result.Rejected)
	})

	t.Run("a malformed covered line is ignored", func(t *testing.T) {
		result, _ := covered(t, "===COVERED: dup.md===\nNOTHING\n")

		assert.NotNil(t, result.Covered)
		assert.Empty(t, result.Covered)
		assert.Empty(t, result.Rejected)
		assert.True(t, result.Nothing)
	})

	t.Run("NOTHING together with a covered line keeps the covered entry", func(t *testing.T) {
		result, _ := covered(t, "NOTHING\n===COVERED: dup.md BY: keeper.md===\n")

		assert.Equal(t, map[string][]string{"dup.md": {"keeper.md"}}, result.Covered)
		assert.False(t, result.Nothing)
	})

	t.Run("a candidate can be covered by a file written in the same answer", func(t *testing.T) {
		result, _ := covered(t, "===COVERED: dup.md BY: fresh.md===\n===FILE: fresh.md===\n"+validEntry+"===END===\n")

		assert.Equal(t, []string{"fresh.md"}, result.Applied)
		assert.Equal(t, map[string][]string{"dup.md": {"fresh.md"}}, result.Covered)
	})

	older := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	dated := func(at time.Time) string {
		return string(frontmatter.SetUpdated([]byte(validEntry), at))
	}
	applyDated := func(t *testing.T, existing, input string, dates map[string]time.Time) string {
		t.Helper()
		memoryDir := t.TempDir()
		target := filepath.Join(memoryDir, "foo.md")
		if existing != "" {
			require.NoError(t, os.WriteFile(target, []byte(existing), 0o600))
		}
		_, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, SourceDates: dates}, strings.NewReader(input))
		require.NoError(t, err)
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		return string(content)
	}
	sourced := func(written string) string {
		return "===FILE: foo.md FROM: a.md, b.md===\n" + written + "===END===\n"
	}

	t.Run("the newest source date wins", func(t *testing.T) {
		got := applyDated(t, "", sourced(validEntry), map[string]time.Time{"a.md": older, "b.md": newer})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("an existing newer note keeps its date", func(t *testing.T) {
		got := applyDated(t, dated(newer), sourced(validEntry), map[string]time.Time{"a.md": older})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("without source dates an overwritten note keeps its date", func(t *testing.T) {
		got := applyDated(t, dated(older), sourced(validEntry), nil)

		assert.Equal(t, dated(older), got)
	})

	t.Run("without source dates an invented date is removed", func(t *testing.T) {
		got := applyDated(t, validEntry, sourced(dated(newer)), nil)

		assert.Equal(t, validEntry, got)
	})

	t.Run("a date written by the model is overwritten", func(t *testing.T) {
		got := applyDated(t, "", sourced(dated(newer)), map[string]time.Time{"a.md": older})

		assert.Equal(t, dated(older), got)
	})

	t.Run("without FROM the name of the op is the source", func(t *testing.T) {
		got := applyDated(t, "", "===FILE: foo.md===\n"+validEntry+"===END===\n", map[string]time.Time{"foo.md": newer})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("an unknown source removes the date of the existing note", func(t *testing.T) {
		got := applyDated(t, dated(older), sourced(dated(newer)), map[string]time.Time{"a.md": newer, "b.md": {}})

		assert.Equal(t, validEntry, got)
	})

	t.Run("dates without any match remove an invented date", func(t *testing.T) {
		got := applyDated(t, "", sourced(dated(newer)), map[string]time.Time{"other.md": older})

		assert.Equal(t, validEntry, got)
	})

	t.Run("an unmatched extra source is ignored", func(t *testing.T) {
		got := applyDated(t, "", sourced(validEntry), map[string]time.Time{"b.md": older})

		assert.Equal(t, dated(older), got)
	})

	t.Run("a dated source over an undated note of another name gives no date", func(t *testing.T) {
		got := applyDated(t, validEntry, sourced(validEntry), map[string]time.Time{"a.md": newer})

		assert.Equal(t, validEntry, got)
	})

	t.Run("a dated source of the own name dates an undated note", func(t *testing.T) {
		got := applyDated(t, validEntry, "===FILE: foo.md FROM: Foo.md===\n"+validEntry+"===END===\n", map[string]time.Time{"Foo.md": newer})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("without FROM a candidate that differs only in spelling is the source", func(t *testing.T) {
		memoryDir := t.TempDir()

		_, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, SourceDates: map[string]time.Time{"Foo_Bar.md": newer}},
			strings.NewReader("===FILE: foo-bar.md===\n"+validEntry+"===END===\n"))

		require.NoError(t, err)
		content, err := os.ReadFile(filepath.Join(memoryDir, "foo-bar.md"))
		require.NoError(t, err)
		assert.Equal(t, dated(newer), string(content))
	})

	coveredLine := "===COVERED: dup.md BY: foo.md===\n"

	t.Run("a covered candidate with a later date dates the covering note", func(t *testing.T) {
		got := applyDated(t, dated(older), coveredLine, map[string]time.Time{"dup.md": newer})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("a covering note without a date stays without one", func(t *testing.T) {
		got := applyDated(t, validEntry, coveredLine, map[string]time.Time{"dup.md": older})

		assert.Equal(t, validEntry, got)
	})

	t.Run("an earlier covered candidate leaves the covering note alone", func(t *testing.T) {
		got := applyDated(t, dated(newer), coveredLine, map[string]time.Time{"dup.md": older})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("a covered candidate of unknown date leaves the covering note alone", func(t *testing.T) {
		got := applyDated(t, dated(older), coveredLine, map[string]time.Time{"dup.md": {}})

		assert.Equal(t, dated(older), got)
	})

	t.Run("a covered candidate dates a note written by the same answer", func(t *testing.T) {
		got := applyDated(t, "", sourced(validEntry)+coveredLine, map[string]time.Time{"a.md": older, "dup.md": newer})

		assert.Equal(t, dated(newer), got)
	})

	t.Run("a covered candidate does not restore a date removed as unknown", func(t *testing.T) {
		got := applyDated(t, dated(older), sourced(validEntry)+coveredLine, map[string]time.Time{"a.md": {}, "dup.md": newer})

		assert.Equal(t, validEntry, got)
	})

	t.Run("a covering note that cannot be read returns an error", func(t *testing.T) {
		memoryDir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(memoryDir, "foo.md"), 0o750))

		_, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: memoryDir, SourceDates: map[string]time.Time{"dup.md": newer}}, strings.NewReader(coveredLine))

		require.ErrorContains(t, err, "read memory file failed")
	})
}

func TestApplyWithSubmitter(t *testing.T) {
	t.Run("valid proposals are submitted and ids reported", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{Created: []string{"new-foo", "new-r.md"}}, nil
			},
		}
		input := "===PROPOSAL: " + layout.Skill("foo") + "===\nskill\n===END===\n" +
			"===PROPOSAL: " + layout.Rule("r.md") + "===\nrule\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Equal(t, []string{"new-foo", "new-r.md"}, result.ProposalIDs)
		assert.Empty(t, result.Proposals)
		assert.Empty(t, result.Rejected)

		calls := submitter.SubmitCalls()
		require.Len(t, calls, 1)
		assert.Equal(t, []pipeline.File{
			{TargetPath: layout.Skill("foo"), Content: "skill\n"},
			{TargetPath: layout.Rule("r.md"), Content: "rule\n"},
		}, calls[0].Files)
	})

	t.Run("submitter rejections are reported", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{Rejected: []RejectedOp{{Name: "r.md", Reason: "open proposal exists"}}}, nil
			},
		}
		input := "===PROPOSAL: " + layout.Rule("r.md") + "===\nrule\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.NoError(t, err)
		assert.Empty(t, result.ProposalIDs)
		assert.Equal(t, []RejectedOp{{Name: "r.md", Reason: "open proposal exists"}}, result.Rejected)
	})

	t.Run("invalid path is rejected without submitting it", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{}, nil
			},
		}
		input := "===PROPOSAL: etc/passwd===\nx\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Equal(t, ReasonInvalidProposalPath, result.Rejected[0].Reason)
		require.Len(t, submitter.SubmitCalls(), 1)
		assert.Empty(t, submitter.SubmitCalls()[0].Files)
	})

	t.Run("secret content is rejected without submitting it", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{}, nil
			},
		}
		input := "===PROPOSAL: " + layout.Rule("r.md") + "===\ntoken ghp_abcdefghijklmnopqrstuvwxyz0123456789\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Empty(t, submitter.SubmitCalls()[0].Files)
	})

	t.Run("hidden character content is rejected without submitting it", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{}, nil
			},
		}
		input := "===PROPOSAL: " + layout.Rule("r.md") + "===\nrule\u200bhidden\n===END===\n"

		result, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, result.Rejected, 1)
		assert.Empty(t, submitter.SubmitCalls()[0].Files)
	})

	t.Run("submitter error is returned", func(t *testing.T) {
		submitter := &MockProposalSubmitter{
			SubmitFunc: func(_ context.Context, _ []pipeline.File) (SubmitOutcome, error) {
				return SubmitOutcome{}, errSubmitFailed
			},
		}
		input := "===PROPOSAL: " + layout.Rule("r.md") + "===\nrule\n===END===\n"

		_, err := Apply(context.Background(), ApplyOptions{ReservesNoteFile: reservesNothing, MemoryDir: t.TempDir(), Submitter: submitter}, strings.NewReader(input))
		require.ErrorIs(t, err, errSubmitFailed)
	})
}

type submitTestError string

func (e submitTestError) Error() string { return string(e) }

const errSubmitFailed submitTestError = "submit failed"
