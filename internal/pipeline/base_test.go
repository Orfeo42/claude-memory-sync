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
		_, err := NewService(repo).Create(context.Background(), "flow", "run", []File{{TargetPath: rulePath, Content: "x", BaseSHA256: strPtr("")}})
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
