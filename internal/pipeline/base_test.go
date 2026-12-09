package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func TestContentSHA256(t *testing.T) {
	assert.Equal(t, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", ContentSHA256(nil))
	assert.Equal(t, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", ContentSHA256([]byte("abc")))
}

func TestValidateBase(t *testing.T) {
	valid := ContentSHA256([]byte("x"))
	cases := []struct {
		name string
		base *string
		ok   bool
	}{
		{"nil", nil, true},
		{"absent", strPtr(BaseAbsent), true},
		{"hash", &valid, true},
		{"empty", strPtr(""), false},
		{"short", strPtr("abcd"), false},
		{"uppercase", strPtr(strings.ToUpper(valid)), false},
		{"not hex", strPtr(strings.Repeat("z", 64)), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBase(File{TargetPath: rulePath, BaseSHA256: tc.base})
			if tc.ok {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, domain.ErrValidation)
		})
	}
}

func TestServiceBaseSHA256(t *testing.T) {
	t.Run("create rejects an invalid base", func(t *testing.T) {
		repo := &MockRepository{}
		_, err := NewService(repo).Create(context.Background(), "flow", "run", "", []File{{TargetPath: rulePath, Content: "x", BaseSHA256: strPtr("")}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.CreateCalls())
	})

	t.Run("revise keeps the stored base when the request sends none", func(t *testing.T) {
		stored := ContentSHA256([]byte("old"))
		sent := ContentSHA256([]byte("sent"))
		repo := &MockRepository{
			GetFunc: func(_ context.Context, id string) (Proposal, error) {
				return Proposal{ID: id, Name: "go.md", Files: []File{{TargetPath: rulePath, Content: "old", BaseSHA256: &stored}}}, nil
			},
			ReplaceFilesFunc: func(_ context.Context, id, _ string, files []File) (Proposal, error) {
				return Proposal{ID: id, Files: files}, nil
			},
		}
		svc := NewService(repo)

		got, err := svc.Revise(context.Background(), "p1", "alice", []File{{TargetPath: rulePath, Content: "new"}})
		require.NoError(t, err)
		assert.Equal(t, &stored, got.Files[0].BaseSHA256)

		got, err = svc.Revise(context.Background(), "p1", "alice", []File{{TargetPath: rulePath, Content: "new", BaseSHA256: &sent}})
		require.NoError(t, err)
		assert.Equal(t, &sent, got.Files[0].BaseSHA256)
	})
}

func TestValidateDeletions(t *testing.T) {
	hash := ContentSHA256([]byte("old"))
	skillA := "global/skills/a/SKILL.md"
	skillB := "global/skills/b/SKILL.md"
	cases := []struct {
		name  string
		files []File
		group string
		ok    bool
	}{
		{"deletion with base", []File{{TargetPath: skillA, BaseSHA256: &hash, Delete: true}}, "a", true},
		{"deletion without base", []File{{TargetPath: skillA, Delete: true}}, "", false},
		{"deletion with absent base", []File{{TargetPath: skillA, BaseSHA256: strPtr(BaseAbsent), Delete: true}}, "", false},
		{"deletion with content", []File{{TargetPath: skillA, Content: "x", BaseSHA256: &hash, Delete: true}}, "", false},
		{"write and delete of two skills", []File{{TargetPath: skillA, Content: "x"}, {TargetPath: skillB, BaseSHA256: &hash, Delete: true}}, "a", true},
		{"several skills", []File{{TargetPath: skillB, Content: "x"}, {TargetPath: skillA, Content: "y"}}, "b", true},
		{"skill and rule", []File{{TargetPath: skillA, Content: "x"}, {TargetPath: rulePath, Content: "y"}}, "", false},
		{"two rules", []File{{TargetPath: rulePath, Content: "x"}, {TargetPath: "global/rules/other.md", Content: "y"}}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			group, err := validateFiles(tc.files)
			if tc.ok {
				require.NoError(t, err)
				assert.Equal(t, tc.group, group)
				return
			}
			require.ErrorIs(t, err, domain.ErrValidation)
		})
	}
}

func TestReviseDeletions(t *testing.T) {
	hash := ContentSHA256([]byte("old"))
	skillA := "global/skills/a/SKILL.md"
	skillB := "global/skills/b/SKILL.md"
	skillC := "global/skills/c/SKILL.md"
	stored := []File{{TargetPath: skillA, Content: "old"}, {TargetPath: skillB, BaseSHA256: &hash, Delete: true}}
	newRepo := func() *MockRepository {
		return &MockRepository{
			GetFunc: func(_ context.Context, id string) (Proposal, error) {
				return Proposal{ID: id, Name: "a", Files: stored}, nil
			},
			ReplaceFilesFunc: func(_ context.Context, id, _ string, files []File) (Proposal, error) {
				return Proposal{ID: id, Files: files}, nil
			},
		}
	}

	t.Run("carries a stored deletion the revision omits", func(t *testing.T) {
		got, err := NewService(newRepo()).Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillA, Content: "new"}})
		require.NoError(t, err)
		assert.Equal(t, []File{{TargetPath: skillA, Content: "new"}, {TargetPath: skillB, BaseSHA256: &hash, Delete: true}}, got.Files)
	})

	t.Run("keeps a listed stored deletion once", func(t *testing.T) {
		got, err := NewService(newRepo()).Revise(context.Background(), "p1", "alice", []File{
			{TargetPath: skillB, BaseSHA256: &hash, Delete: true},
			{TargetPath: skillA, Content: "new"},
		})
		require.NoError(t, err)
		assert.Len(t, got.Files, 2)
	})

	t.Run("refuses adding a deletion", func(t *testing.T) {
		repo := newRepo()
		_, err := NewService(repo).Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillC, BaseSHA256: &hash, Delete: true}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.ReplaceFilesCalls())
	})

	t.Run("refuses writing a deleted path", func(t *testing.T) {
		repo := newRepo()
		_, err := NewService(repo).Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillB, Content: "x"}})
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, repo.ReplaceFilesCalls())
	})

	t.Run("accepts the leading skill in any position", func(t *testing.T) {
		_, err := NewService(newRepo()).Revise(context.Background(), "p1", "alice", []File{
			{TargetPath: skillC, Content: "z"},
			{TargetPath: skillA, Content: "new"},
		})
		require.NoError(t, err)
	})

	t.Run("refuses a revision without the proposal group", func(t *testing.T) {
		repo := &MockRepository{
			GetFunc: func(_ context.Context, id string) (Proposal, error) {
				return Proposal{ID: id, Name: "a", Files: []File{{TargetPath: skillB, Content: "old"}}}, nil
			},
		}
		_, err := NewService(repo).Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillC, Content: "z"}})
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestReviseKeepsNotes(t *testing.T) {
	hash := ContentSHA256([]byte("old"))
	skillA := "global/skills/a/SKILL.md"
	skillB := "global/skills/b/SKILL.md"
	stored := []File{{TargetPath: skillA, Content: "old", Note: "first"}, {TargetPath: skillB, BaseSHA256: &hash, Delete: true, Note: "obsolete"}}
	var replaced []File
	repo := &MockRepository{
		GetFunc: func(_ context.Context, id string) (Proposal, error) {
			return Proposal{ID: id, Name: "a", Reason: "why", Files: stored}, nil
		},
		ReplaceFilesFunc: func(_ context.Context, id, _ string, files []File) (Proposal, error) {
			replaced = files
			return Proposal{ID: id, Reason: "why", Files: files}, nil
		},
	}
	svc := NewService(repo)

	t.Run("empty note keeps the stored one and a stored deletion keeps its note", func(t *testing.T) {
		got, err := svc.Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillA, Content: "new"}})
		require.NoError(t, err)
		assert.Equal(t, "why", got.Reason)
		assert.Equal(t, "first", replaced[0].Note)
		assert.Equal(t, "obsolete", replaced[1].Note)
	})

	t.Run("incoming note wins", func(t *testing.T) {
		_, err := svc.Revise(context.Background(), "p1", "alice", []File{{TargetPath: skillA, Content: "new", Note: "second"}})
		require.NoError(t, err)
		assert.Equal(t, "second", replaced[0].Note)
	})
}
