package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flowcheck"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/llm"
)

func TestParseFlags(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		cfg, err := parseFlags(nil)

		require.NoError(t, err)
		assert.Equal(t, flowcheck.SetMain, cfg.set)
		assert.Equal(t, 3, cfg.runs)
	})

	t.Run("repeated params", func(t *testing.T) {
		cfg, err := parseFlags([]string{"--param", "a=1", "--param", "b=x=y", "--runs", "1"})

		require.NoError(t, err)
		assert.Equal(t, []flowcheck.Param{{Key: "a", Value: "1"}, {Key: "b", Value: "x=y"}}, cfg.overrides.Params)
	})

	t.Run("runs below one", func(t *testing.T) {
		_, err := parseFlags([]string{"--runs", "0"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("param without a value sign", func(t *testing.T) {
		_, err := parseFlags([]string{"--param", "a"})

		require.ErrorContains(t, err, "param must be key=value")
	})

	t.Run("unknown flag is returned", func(t *testing.T) {
		_, err := parseFlags([]string{"--made-up"})

		require.ErrorContains(t, err, "made-up")
	})

	t.Run("params as text", func(t *testing.T) {
		params := paramFlags{{Key: "a", Value: "1"}, {Key: "b", Value: "2"}}

		assert.Equal(t, "a=1,b=2", params.String())
	})
}

func TestExecute(t *testing.T) {
	t.Run("bad flag", func(t *testing.T) {
		assert.Equal(t, 1, execute([]string{"--made-up"}))
	})

	t.Run("param without a value sign", func(t *testing.T) {
		assert.Equal(t, 1, execute([]string{"--param", "a"}))
	})

	t.Run("short help", func(t *testing.T) {
		assert.Equal(t, 0, execute([]string{"-h"}))
	})

	t.Run("long help", func(t *testing.T) {
		assert.Equal(t, 0, execute([]string{"--help"}))
	})
}

func TestWorkDirectory(t *testing.T) {
	t.Run("temporary directory", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())

		dir, err := workDirectory("")

		require.NoError(t, err)
		assert.DirExists(t, dir)
	})

	t.Run("absent directory is created", func(t *testing.T) {
		want := filepath.Join(t.TempDir(), "keep")

		dir, err := workDirectory(want)

		require.NoError(t, err)
		assert.Equal(t, want, dir)
		assert.DirExists(t, dir)
	})

	t.Run("directory that is not empty", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "f"), nil, 0o600))

		_, err := workDirectory(dir)

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

const madeUpSet = `
rules:
  - {file: made-up.md, content: "Always log the request id."}
sessions:
  - project: HOME-made-up
    entries:
      - {at: 2026-12-01T10:00:00Z, kind: user, text: "Look at the made-up queue."}
cases:
  - {name: one, category: control, kept: ["request id"]}
`

func TestRun(t *testing.T) {
	set, err := flowcheck.Parse([]byte(madeUpSet))
	require.NoError(t, err)
	models := &flowcheck.MockModels{InFunc: func(string) flows.LLM {
		return &flows.MockLLM{RunFunc: func(context.Context, llm.Request) (string, error) {
			return "", domain.Error(&domain.UpstreamError{API: "claude", StatusCode: http.StatusBadGateway}, "run claude cli")
		}}
	}}

	t.Run("writes the report as text and JSON and leaves the kept directory", func(t *testing.T) {
		keep := filepath.Join(t.TempDir(), "keep")
		file := filepath.Join(t.TempDir(), "report.json")
		var out strings.Builder

		report, err := run(t.Context(), config{runs: 1, keep: keep, jsonFile: file}, set, models, &out)

		require.NoError(t, err)
		require.Len(t, report.Runs, 1)
		assert.NotEmpty(t, report.Runs[0].NotMeasured)
		assert.Contains(t, out.String(), "control  one  not measured\n")
		assert.DirExists(t, filepath.Join(keep, "run-1", "work"))
		written, err := os.ReadFile(file)
		require.NoError(t, err)
		var decoded flowcheck.Report
		require.NoError(t, json.Unmarshal(written, &decoded))
		assert.Equal(t, report.Cases, decoded.Cases)
		assert.Equal(t, report.Runs[0].NotMeasured, decoded.Runs[0].NotMeasured)
	})

	t.Run("report file in a missing directory fails before any model call", func(t *testing.T) {
		unused := &flowcheck.MockModels{}
		cfg := config{runs: 1, jsonFile: filepath.Join(t.TempDir(), "missing", "report.json")}

		_, err := run(t.Context(), cfg, set, unused, io.Discard)

		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Empty(t, unused.InCalls())
	})

	t.Run("removes the temporary directory", func(t *testing.T) {
		temp := t.TempDir()
		t.Setenv("TMPDIR", temp)

		_, err := run(t.Context(), config{runs: 1}, set, models, io.Discard)

		require.NoError(t, err)
		entries, err := os.ReadDir(temp)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("unknown param stops before any repetition", func(t *testing.T) {
		cfg := config{runs: 1, overrides: flowcheck.Overrides{Params: []flowcheck.Param{{Key: "made_up", Value: "1"}}}}

		_, err := run(t.Context(), cfg, set, &flowcheck.MockModels{}, io.Discard)

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
