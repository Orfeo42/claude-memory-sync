package extractpreview

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/sessionextract"
)

func userLine(uuid, text string) string {
	return `{"type":"user","uuid":"` + uuid + `","timestamp":"2026-01-02T03:04:05Z","message":{"content":"` + text + `"}}` + "\n"
}

func writeLog(t *testing.T, claude, rel, content string) {
	t.Helper()
	path := filepath.Join(claude, "projects", filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	files := []string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(rel))
		return err
	}))
	return files
}

func TestRun(t *testing.T) {
	ctx := context.Background()

	fixture := func(t *testing.T) string {
		t.Helper()
		claude := t.TempDir()
		writeLog(t, claude, "beta-project/s2.jsonl", userLine("b1", "hello from beta"))
		writeLog(t, claude, "alpha-project/s1.jsonl", userLine("a1", "hello from alice"))
		writeLog(t, claude, "alpha-project/s1/subagents/agent.jsonl", userLine("a2", "subagent text"))
		return claude
	}

	t.Run("writes one private file per log at the same relative path", func(t *testing.T) {
		claude := fixture(t)
		out := filepath.Join(t.TempDir(), "new", "out")

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{
			"alpha-project/s1.jsonl", "alpha-project/s1/subagents/agent.jsonl", "beta-project/s2.jsonl",
		}, filesUnder(t, out))
		data, err := os.ReadFile(filepath.Join(out, "alpha-project", "s1.jsonl"))
		require.NoError(t, err)
		assert.JSONEq(t, `{"time":"2026-01-02T03:04:05Z","kind":"user","text":"hello from alice"}`, strings.TrimSpace(string(data)))
		file, err := os.Stat(filepath.Join(out, "alpha-project", "s1.jsonl"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), file.Mode().Perm())
		dir, err := os.Stat(filepath.Join(out, "alpha-project", "s1", "subagents"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
		root, err := os.Stat(out)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), root.Mode().Perm())
	})

	t.Run("reports projects sorted with session, subagent and size counts", func(t *testing.T) {
		claude := fixture(t)
		out := t.TempDir()

		report, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.NoError(t, err)
		require.Len(t, report.Projects, 2)
		alpha := report.Projects[0]
		assert.Equal(t, "alpha-project", alpha.Project)
		assert.Equal(t, "beta-project", report.Projects[1].Project)
		assert.Equal(t, 1, alpha.Sessions)
		assert.Equal(t, 1, alpha.SubagentSessions)
		assert.Equal(t, 2, alpha.Stats.Entries)
		assert.Equal(t, int64(len(userLine("a1", "hello from alice"))+len(userLine("a2", "subagent text"))), alpha.SourceBytes)
		first, err := os.Stat(filepath.Join(out, "alpha-project", "s1.jsonl"))
		require.NoError(t, err)
		second, err := os.Stat(filepath.Join(out, "alpha-project", "s1", "subagents", "agent.jsonl"))
		require.NoError(t, err)
		assert.Equal(t, first.Size()+second.Size(), alpha.ExtractBytes)
		assert.Positive(t, alpha.CompressedBytes)
	})

	t.Run("processes only the selected project", func(t *testing.T) {
		claude := fixture(t)
		out := t.TempDir()

		report, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out, Project: "beta-project"})

		require.NoError(t, err)
		require.Len(t, report.Projects, 1)
		assert.Equal(t, []string{"beta-project/s2.jsonl"}, filesUnder(t, out))
	})

	t.Run("rejects an unknown project", func(t *testing.T) {
		claude := fixture(t)
		out := filepath.Join(t.TempDir(), "out")

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out, Project: "nope"})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, out)
	})

	t.Run("rejects a Claude dir without session logs", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "out")

		_, err := Run(ctx, Options{ClaudeDir: filepath.Join(t.TempDir(), "nope"), OutDir: out})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, out)
	})

	t.Run("refuses a non-empty output dir", func(t *testing.T) {
		claude := fixture(t)
		out := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(out, "keep"), nil, 0o600))

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.ErrorIs(t, err, domain.ErrValidation)
		resolved, evalErr := filepath.EvalSymlinks(out)
		require.NoError(t, evalErr)
		assert.Equal(t, resolved, domain.ErrorAttrs(err)[0].Value.String())
		assert.Equal(t, []string{"keep"}, filesUnder(t, out))
	})

	t.Run("refuses an output path that is a file", func(t *testing.T) {
		claude := fixture(t)
		out := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(out, nil, 0o600))

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("refuses an output dir inside the Claude dir", func(t *testing.T) {
		claude := fixture(t)
		out := filepath.Join(claude, "preview", "deep")

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, filepath.Join(claude, "preview"))
	})

	t.Run("refuses an output dir symlinked into the Claude dir", func(t *testing.T) {
		claude := fixture(t)
		link := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(claude, link))

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: filepath.Join(link, "preview")})

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.NoDirExists(t, filepath.Join(claude, "preview"))
	})

	t.Run("writes no file for a session with nothing kept", func(t *testing.T) {
		claude := t.TempDir()
		writeLog(t, claude, "alpha-project/empty.jsonl", `{"type":"summary"}`+"\n")
		out := t.TempDir()

		report, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.NoError(t, err)
		assert.Empty(t, filesUnder(t, out))
		assert.Equal(t, 1, report.Total().Sessions)
		assert.Zero(t, report.Total().CompressedBytes)
	})

	t.Run("counts an unreadable log and writes the rest", func(t *testing.T) {
		claude := fixture(t)
		writeLog(t, claude, "alpha-project/locked.jsonl", userLine("x", "locked content"))
		require.NoError(t, os.Chmod(filepath.Join(claude, "projects", "alpha-project", "locked.jsonl"), 0o000))
		out := t.TempDir()

		report, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out})

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, "alpha-project/locked.jsonl", domain.ErrorAttrs(err)[0].Value.String())
		assert.NotContains(t, err.Error(), "locked.jsonl")
		assert.NotContains(t, err.Error(), claude)
		assert.NotContains(t, err.Error(), "locked content")
		assert.Equal(t, 1, report.Total().Failed)
		assert.Equal(t, 2, report.Total().Sessions)
		assert.Len(t, filesUnder(t, out), 3)
	})

	t.Run("carries the cause when the output dir cannot be written", func(t *testing.T) {
		claude := fixture(t)
		out := t.TempDir()
		require.NoError(t, os.Chmod(out, 0o500))

		_, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out, Project: "beta-project"})

		require.ErrorIs(t, err, domain.ErrInternal)
		attrs := domain.ErrorAttrs(err)
		assert.Equal(t, "cause", attrs[1].Key)
		assert.NotEmpty(t, attrs[1].Value.String())
	})

	t.Run("keeps a known secret out of every output file", func(t *testing.T) {
		secret := "plainword" + "marker" + "value"
		claude := t.TempDir()
		writeLog(t, claude, "alpha-project/s1.jsonl", userLine("a", "key is "+secret))
		writeLog(t, claude, "alpha-project/s1/subagents/a.jsonl", userLine("b", secret+" again"))
		out := t.TempDir()

		report, err := Run(ctx, Options{ClaudeDir: claude, OutDir: out, KnownSecrets: []string{secret}})

		require.NoError(t, err)
		assert.Equal(t, 2, report.Total().Stats.Redacted)
		assert.Equal(t, 1, report.KnownSecrets)
		files := filesUnder(t, out)
		require.Len(t, files, 2)
		first, err := os.ReadFile(filepath.Join(out, files[0]))
		require.NoError(t, err)
		second, err := os.ReadFile(filepath.Join(out, files[1]))
		require.NoError(t, err)
		assert.NotContains(t, string(first)+string(second), secret)
	})

	t.Run("counts only the accepted known secrets", func(t *testing.T) {
		report, err := Run(ctx, Options{ClaudeDir: fixture(t), OutDir: t.TempDir(), KnownSecrets: []string{"plainword" + "marker", "short"}})

		require.NoError(t, err)
		assert.Equal(t, 1, report.KnownSecrets)
	})

	t.Run("stops on a cancelled context", func(t *testing.T) {
		claude := fixture(t)
		out := t.TempDir()
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		report, err := Run(cancelled, Options{ClaudeDir: claude, OutDir: out})

		require.ErrorIs(t, err, context.Canceled)
		assert.Empty(t, report.Projects)
		assert.Empty(t, filesUnder(t, out))
	})
}

func TestWriteDropped(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("writes one private line per drop in log path order", func(t *testing.T) {
		out := t.TempDir()
		logs := []logFile{{rel: "beta-project/s2.jsonl"}, {rel: "alpha-project/s1.jsonl"}}
		results := []logResult{
			{dropped: []sessionextract.Drop{{Time: at, Kind: sessionextract.KindToolOutput, Tool: "Bash", Reason: "beta reason", Call: "env"}}},
			{dropped: []sessionextract.Drop{{Time: at, Kind: sessionextract.KindUser, Reason: "alpha reason"}}},
		}

		require.NoError(t, writeDropped(out, logs, results))

		data, err := os.ReadFile(filepath.Join(out, "dropped.jsonl"))
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		require.Len(t, lines, 2)
		assert.JSONEq(t, `{"log":"alpha-project/s1.jsonl","time":"2026-01-02T03:04:05Z","kind":"user","reason":"alpha reason"}`, lines[0])
		assert.JSONEq(t, `{"log":"beta-project/s2.jsonl","time":"2026-01-02T03:04:05Z","kind":"tool_output","tool":"Bash","reason":"beta reason","call":"env"}`, lines[1])
		info, err := os.Stat(filepath.Join(out, "dropped.jsonl"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("writes no file when nothing was dropped", func(t *testing.T) {
		out := t.TempDir()

		require.NoError(t, writeDropped(out, []logFile{{rel: "alpha-project/s1.jsonl"}}, []logResult{{}}))

		assert.Empty(t, filesUnder(t, out))
	})

	t.Run("fails with the dir as attribute when the file cannot be written", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "missing")
		results := []logResult{{dropped: []sessionextract.Drop{{Time: at, Reason: "r"}}}}

		err := writeDropped(out, []logFile{{rel: "alpha-project/s1.jsonl"}}, results)

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, out, domain.ErrorAttrs(err)[0].Value.String())
	})
}

func TestSummarize(t *testing.T) {
	t.Run("counts the drop reasons of all logs", func(t *testing.T) {
		logs := []logFile{{rel: "alpha-project/s1.jsonl"}, {rel: "beta-project/s2.jsonl"}}
		results := []logResult{
			{done: true, dropped: []sessionextract.Drop{{Reason: "a"}, {Reason: "b"}}},
			{done: true, dropped: []sessionextract.Drop{{Reason: "a"}}},
		}

		report, errs := summarize(logs, results)

		assert.Empty(t, errs)
		assert.Equal(t, map[string]int{"a": 2, "b": 1}, report.Reasons)
	})
}

func TestCancelReader(t *testing.T) {
	t.Run("reads while not cancelled", func(t *testing.T) {
		data, err := io.ReadAll(cancelReader{done: context.Background().Done(), reader: strings.NewReader("abc")})

		require.NoError(t, err)
		assert.Equal(t, "abc", string(data))
	})

	t.Run("stops in the middle of a stream once cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		reader := cancelReader{done: ctx.Done(), reader: strings.NewReader("abcdef")}
		buffer := make([]byte, 3)
		_, err := reader.Read(buffer)
		require.NoError(t, err)

		cancel()
		_, err = reader.Read(buffer)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestExtractLog(t *testing.T) {
	t.Run("writes nothing and is not done when cancelled", func(t *testing.T) {
		claude := t.TempDir()
		writeLog(t, claude, "alpha-project/s1.jsonl", userLine("a", "hello"))
		extractor, err := sessionextract.New(nil)
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		out := t.TempDir()

		result := extractLog(ctx, extractor, filepath.Join(claude, "projects"), out, "alpha-project/s1.jsonl")

		assert.False(t, result.done)
		require.NoError(t, result.err)
		assert.Empty(t, filesUnder(t, out))
	})
}
