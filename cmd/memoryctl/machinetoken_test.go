package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machines"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	original := os.Stdout
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = original })

	fn()

	require.NoError(t, writer.Close())
	os.Stdout = original

	out, err := io.ReadAll(reader)
	require.NoError(t, err)

	return string(out)
}

func TestCmdMachineToken(t *testing.T) {
	ctx := context.Background()

	t.Run("prints only a token that authenticates the machine", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "state", "machines.json")

		var err error
		out := captureStdout(t, func() {
			err = cmdMachineToken(ctx, []string{"--machines-file", file, "--name", "machine-a"})
		})

		require.NoError(t, err)
		require.True(t, strings.HasSuffix(out, "\n"))
		token := strings.TrimSuffix(out, "\n")
		assert.NotEmpty(t, token)
		assert.NotContains(t, token, "\n")

		machine, err := machines.Store{Path: file}.Authenticate(ctx, token)
		require.NoError(t, err)
		assert.Equal(t, "machine-a", machine.Name)
	})

	t.Run("invalid name fails", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "machines.json")

		var err error
		out := captureStdout(t, func() {
			err = cmdMachineToken(ctx, []string{"--machines-file", file, "--name", "../bad"})
		})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Empty(t, out)
	})

	t.Run("missing machines file flag fails", func(t *testing.T) {
		err := cmdMachineToken(ctx, []string{"--name", "machine-a"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing name flag fails", func(t *testing.T) {
		err := cmdMachineToken(ctx, []string{"--machines-file", filepath.Join(t.TempDir(), "machines.json")})

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
