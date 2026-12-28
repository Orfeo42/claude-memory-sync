package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-memory-sync/internal/workrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline/client"
)

const (
	newRuleText = "---\nname: git\ndescription: Git rules\n---\nuse tiny commits\n"
)

func recordingPipeline(got *client.CreateChangeRequest) *MockPipeline {
	return &MockPipeline{CreateChangeFunc: func(_ context.Context, req client.CreateChangeRequest) (changes.Change, error) {
		*got = req
		return changes.Change{ID: "c1", Kind: req.Kind, Reason: req.Reason, Summary: req.Summary, Paths: req.Paths, CommitSHA: req.CommitSHA}, nil
	}}
}

func request(content string) SaveRequest {
	return SaveRequest{Path: rulePath, Content: content, BaseSHA256: Hash([]byte(gitRule))}
}

func TestSave(t *testing.T) {
	t.Run("commits only that path, pushes and records one change", func(t *testing.T) {
		f := newFixture(t)
		before := f.originHead(t)
		var rec client.CreateChangeRequest
		req := request(newRuleText)
		req.Reason = "tighten wording"

		got, err := f.service(recordingPipeline(&rec)).Save(context.Background(), req)

		require.NoError(t, err)
		head := f.originHead(t)
		assert.NotEqual(t, before, head)
		assert.Equal(t, newRuleText, f.originFile(t, rulePath))
		assert.Equal(t, rulePath+"\n", gittest.RunGit(t, f.origin, nil, "diff", "--name-only", before, head))
		assert.Equal(t, "library: edit "+rulePath, strings.TrimSpace(gittest.RunGit(t, f.origin, nil, "log", "-1", "--format=%s")))
		assert.Equal(t, head, rec.CommitSHA)
		assert.Equal(t, changes.KindRewritten, rec.Kind)
		assert.Equal(t, "tighten wording", rec.Reason)
		assert.Equal(t, "edited "+rulePath, rec.Summary)
		assert.Equal(t, []string{rulePath}, rec.Paths)
		assert.Equal(t, "library", rec.Flow)
		assert.NotEmpty(t, rec.RunID)
		assert.Equal(t, "c1", got.ID)
	})

	t.Run("default reason when none is given", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), request(newRuleText))

		require.NoError(t, err)
		assert.Equal(t, DefaultReason, rec.Reason)
	})

	t.Run("a project note with valid frontmatter is saved", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest
		updated := strings.Replace(note, "body", "new body", 1)

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), SaveRequest{Path: notePath, Content: updated, BaseSHA256: Hash([]byte(note))})

		require.NoError(t, err)
		assert.Equal(t, updated, string(frontmatter.SetUpdated([]byte(f.originFile(t, notePath)), time.Time{})))
	})

	t.Run("a saved note is dated now", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest
		updated := strings.Replace(note, "body", "new body", 1)
		before := time.Now().Truncate(time.Millisecond)

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), SaveRequest{Path: notePath, Content: updated, BaseSHA256: Hash([]byte(note))})

		require.NoError(t, err)
		doc, err := frontmatter.Parse([]byte(f.originFile(t, notePath)))
		require.NoError(t, err)
		assert.WithinRange(t, doc.Updated, before, time.Now())
	})

	t.Run("a note date changed by hand is kept", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest
		updated := strings.Replace(note, "type: project\n", "type: project\nupdated: 2025-05-05T05:05:05.000Z\n", 1)

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), SaveRequest{Path: notePath, Content: updated, BaseSHA256: Hash([]byte(note))})

		require.NoError(t, err)
		assert.Equal(t, updated, f.originFile(t, notePath))
	})

	t.Run("a note with a quoted updated key is stored parseable", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest
		updated := strings.Replace(note, "type: project\n", "type: project\n\"updated\": 2026-01-01\n", 1)

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), SaveRequest{Path: notePath, Content: updated, BaseSHA256: Hash([]byte(note))})

		require.NoError(t, err)
		_, err = frontmatter.Parse([]byte(f.originFile(t, notePath)))
		require.NoError(t, err)
	})

	t.Run("a rule is written as given", func(t *testing.T) {
		f := newFixture(t)
		var rec client.CreateChangeRequest

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), request(newRuleText))

		require.NoError(t, err)
		assert.Equal(t, newRuleText, f.originFile(t, rulePath))
	})

	t.Run("a project note without frontmatter is rejected", func(t *testing.T) {
		f := newFixture(t)
		p := &MockPipeline{}

		_, err := f.service(p).Save(context.Background(), SaveRequest{Path: notePath, Content: "plain\n", BaseSHA256: Hash([]byte(note))})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Contains(t, domain.UserMessage(err), "frontmatter")
		assert.Empty(t, p.CreateChangeCalls())
	})

	t.Run("a stale base hash is a conflict and nothing changes", func(t *testing.T) {
		f := newFixture(t)
		before := f.originHead(t)
		req := request(newRuleText)
		req.BaseSHA256 = Hash([]byte("something else"))
		p := &MockPipeline{}

		_, err := f.service(p).Save(context.Background(), req)

		require.ErrorIs(t, err, domain.ErrConflict)
		assert.Equal(t, "the file changed since it was loaded", domain.UserMessage(err))
		assert.Equal(t, before, f.originHead(t))
		assert.Empty(t, p.CreateChangeCalls())
	})

	t.Run("a secret is rejected", func(t *testing.T) {
		f := newFixture(t)
		before := f.originHead(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), request("password = hunter2\napi_key = AKIAIOSFODNN7EXAMPLE\n-----BEGIN RSA PRIVATE KEY-----\n"))

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, before, f.originHead(t))
	})

	t.Run("a hidden character is rejected", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), request("text\u200bhidden\n"))

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty content is rejected", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), request("  \n"))

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("identical content is rejected", func(t *testing.T) {
		f := newFixture(t)
		before := f.originHead(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), request(gitRule))

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Equal(t, before, f.originHead(t))
	})

	t.Run("a path outside the allowed locations is rejected", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), SaveRequest{Path: archivedPath, Content: "x\n", BaseSHA256: Hash([]byte("old\n"))})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("a missing file is not found", func(t *testing.T) {
		f := newFixture(t)

		_, err := f.service(&MockPipeline{}).Save(context.Background(), SaveRequest{Path: layout.Rule("none.md"), Content: "x\n", BaseSHA256: Hash(nil)})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("a failed record reverts the edit and pushes the revert", func(t *testing.T) {
		f := newFixture(t)
		p := &MockPipeline{CreateChangeFunc: func(_ context.Context, _ client.CreateChangeRequest) (changes.Change, error) {
			return changes.Change{}, domain.Error(domain.ErrUpstream, "pipeline down")
		}}

		_, err := f.service(p).Save(context.Background(), request(newRuleText))

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Equal(t, gitRule, f.originFile(t, rulePath))
		onDisk, readErr := os.ReadFile(filepath.Join(f.opts.WorkDir, filepath.FromSlash(rulePath)))
		require.NoError(t, readErr)
		assert.Equal(t, gitRule, string(onDisk))
		assert.Contains(t, gittest.RunGit(t, f.origin, nil, "log", "-1", "--format=%s"), "Revert")
	})

	t.Run("a failed push drops the local commit and records nothing", func(t *testing.T) {
		f := newFixture(t)
		hook := filepath.Join(f.origin, "hooks", "pre-receive")
		require.NoError(t, os.MkdirAll(filepath.Dir(hook), 0o750))
		require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o700))
		before := f.originHead(t)
		p := &MockPipeline{}

		_, err := f.service(p).Save(context.Background(), request(newRuleText))

		require.Error(t, err)
		assert.Equal(t, before, f.originHead(t))
		assert.Equal(t, before, strings.TrimSpace(gittest.RunGit(t, f.opts.WorkDir, nil, "rev-parse", "HEAD")))
		onDisk, readErr := os.ReadFile(filepath.Join(f.opts.WorkDir, filepath.FromSlash(rulePath)))
		require.NoError(t, readErr)
		assert.Equal(t, gitRule, string(onDisk))
		assert.Empty(t, p.CreateChangeCalls())
	})

	t.Run("saving into an empty store after an earlier sync is not found", func(t *testing.T) {
		f := newFixture(t)
		require.NoError(t, os.RemoveAll(f.origin))
		gittest.InitBareRepo(t, f.origin)
		f.opts.WorkDir = filepath.Join(t.TempDir(), "fresh")
		require.NoError(t, workrepo.EnsureWork(t.Context(), f.opts.ReposDir, f.opts.WorkDir))
		var rec client.CreateChangeRequest

		_, err := f.service(recordingPipeline(&rec)).Save(context.Background(), request(newRuleText))

		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
