package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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

	fakeClaude := func(t *testing.T, script string) string {
		t.Helper()
		bin := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/usr/bin/env bash\ncat > /dev/null\n"+script), 0o700))
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("HOME", t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		t.Setenv("ANTHROPIC_API_KEY", "")
		t.Setenv("TMPDIR", t.TempDir())
		return filepath.Join(t.TempDir(), "report.json")
	}

	t.Run("a model that cannot be called", func(t *testing.T) {
		file := fakeClaude(t, "exit 1\n")

		assert.Equal(t, 1, execute([]string{"--runs", "1", "--json", file}))
	})

	t.Run("failed cases of a measured run", func(t *testing.T) {
		file := fakeClaude(t, `if [[ "$*" == *--json-schema* ]]; then
	printf '%s' '{"subtype":"success","is_error":false,"structured_output":{"lessons":[]}}'
else
	printf 'NOTHING'
fi
`)

		assert.Equal(t, 0, execute([]string{"--runs", "1", "--json", file}))

		written, err := os.ReadFile(file)
		require.NoError(t, err)
		var report flowcheck.Report
		require.NoError(t, json.Unmarshal(written, &report))
		require.Len(t, report.Runs, 1)
		assert.Empty(t, report.Runs[0].NotMeasured)
		assert.True(t, slices.ContainsFunc(report.Cases, func(c flowcheck.CaseResult) bool { return c.Measured == 1 && c.Passed == 0 }))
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

	earlier := strings.Repeat("earlier report\n", 1000)

	t.Run("an earlier longer report is replaced", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "report.json")
		require.NoError(t, os.WriteFile(file, []byte(earlier), 0o600))

		report, err := run(t.Context(), config{runs: 1, jsonFile: file}, set, models, io.Discard)

		require.NoError(t, err)
		written, err := os.ReadFile(file)
		require.NoError(t, err)
		var decoded flowcheck.Report
		require.NoError(t, json.Unmarshal(written, &decoded))
		assert.Equal(t, report.Cases, decoded.Cases)
	})

	t.Run("a cancelled run keeps the earlier report", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "report.json")
		require.NoError(t, os.WriteFile(file, []byte(earlier), 0o600))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := run(ctx, config{runs: 1, jsonFile: file}, set, models, io.Discard)

		require.ErrorIs(t, err, context.Canceled)
		written, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, earlier, string(written))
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

func TestWriteReport(t *testing.T) {
	t.Run("a target that cannot be emptied", func(t *testing.T) {
		device, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		require.NoError(t, err)

		require.NoError(t, writeReport(device, flowcheck.Report{}))
	})
}
