package flowcheck

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/flows/prompts"
	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/runs"
)

const repeatSet = `
notes:
  - project: HOME-made-up
    file: a.md
    content: "---\nname: a\ndescription: first\ntype: project\n---\nthe queue listens on port 7001\n"
  - project: HOME-made-up
    file: b.md
    content: "---\nname: b\ndescription: second\ntype: project\n---\nthe queue listens on port 7001\n"
sessions:
  - project: HOME-made-up
    entries:
      - {at: 2026-12-01T10:00:00Z, kind: user, text: "Please look at the made-up queue."}
cases:
  - name: merged
    category: duplicates
    once: ["port 7001"]
  - name: untouched
    category: control
    unchanged: ["HOME-made-up/a.md", "HOME-made-up/b.md"]
`

const mergePlan = "===MERGE: a.md <= b.md===\n---\nname: a\ndescription: merged\ntype: project\n---\nthe queue listens on port 7001\n===END===\n"

type cannedModel struct {
	mu       sync.Mutex
	answers  map[string]string
	failWith map[string]error
	requests []llm.Request
}

func newCannedModel() *cannedModel {
	return &cannedModel{
		answers: map[string]string{
			"lessons-extract": `{"lessons":[]}`,
			"dream-plan":      "NOTHING",
			"dream-fidelity":  `{"blocked": []}`,
			"dream-topics":    "NOTHING",
		},
		failWith: map[string]error{},
	}
}

func (m *cannedModel) run(_ context.Context, req llm.Request) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, req)
	first, _, _ := strings.Cut(req.Prompt, "\n")
	name := strings.TrimPrefix(first, "PROMPT:")
	if err := m.failWith[name]; err != nil {
		return "", err
	}
	return m.answers[name], nil
}

func markerPrompts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range prompts.Names() {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name+".md"), []byte("PROMPT:"+name), 0o600))
	}
	return dir
}

func runSet(t *testing.T, count int, params []Param, models Models) Report {
	t.Helper()
	set, err := Parse([]byte(repeatSet))
	require.NoError(t, err)
	settings, err := NewSettings(t.Context(), Overrides{PromptsDir: markerPrompts(t), Params: params})
	require.NoError(t, err)
	report, err := Run(t.Context(), Options{Set: set, Runs: count, Dir: t.TempDir(), Settings: settings, Models: models})
	require.NoError(t, err)
	return report
}

func modelsFor(model *cannedModel) *MockModels {
	return &MockModels{InFunc: func(string) flows.LLM { return &flows.MockLLM{RunFunc: model.run} }}
}

func TestRun(t *testing.T) {
	t.Run("nothing to learn and nothing to change", func(t *testing.T) {
		models := modelsFor(newCannedModel())

		report := runSet(t, 1, nil, models)

		require.Len(t, report.Runs, 1)
		assert.Empty(t, report.Runs[0].NotMeasured)
		assert.Empty(t, report.Runs[0].FailedSteps)
		assert.Equal(t, []FlowRun{
			{Flow: flows.Lessons, Calls: 1, Status: runs.StatusSucceeded},
			{Flow: flows.Dream, Calls: 2, Status: runs.StatusSucceeded},
		}, report.Runs[0].Flows)
		assert.Equal(t, 0, report.Cases[0].Passed)
		assert.Equal(t, 1, report.Cases[1].Passed)
		require.Len(t, models.InCalls(), 1)
		assert.Equal(t, "run-1", filepath.Base(models.InCalls()[0].Dir))
	})

	t.Run("a dream merge makes the once case pass", func(t *testing.T) {
		model := newCannedModel()
		model.answers["dream-plan"] = mergePlan

		report := runSet(t, 1, nil, modelsFor(model))

		assert.Equal(t, 1, report.Cases[0].Passed)
		assert.Equal(t, 0, report.Cases[1].Passed)
		assert.Contains(t, report.Cases[1].Reasons, ReasonCount{Reason: "removed: HOME-made-up/b.md", Count: 1})
	})

	t.Run("no model call is not measured", func(t *testing.T) {
		report := runSet(t, 1, []Param{{Key: flows.ParamLessonsMaxCalls, Value: "0"}}, modelsFor(newCannedModel()))

		assert.Equal(t, "lessons made no model call", report.Runs[0].NotMeasured)
		assert.Equal(t, 0, report.Cases[0].Measured)
	})

	t.Run("upstream failure is not measured", func(t *testing.T) {
		model := newCannedModel()
		model.failWith["dream-plan"] = domain.Error(&domain.UpstreamError{API: "claude", StatusCode: http.StatusBadGateway}, "run claude cli")

		report := runSet(t, 1, nil, modelsFor(model))

		assert.Equal(t, "dream: a model call failed: run claude cli: upstream claude returned status 502: ", report.Runs[0].NotMeasured)
		assert.Len(t, report.Runs[0].Flows, 2)
		assert.Equal(t, 0, report.Categories[0].Measured)
	})

	t.Run("any model error is not measured and stops before dream", func(t *testing.T) {
		model := newCannedModel()
		model.failWith["lessons-extract"] = domain.WrapError(llm.ErrAnthropicEnvSet)

		report := runSet(t, 1, nil, modelsFor(model))

		assert.Equal(t, "lessons: a model call failed: "+llm.ErrAnthropicEnvSet.Error(), report.Runs[0].NotMeasured)
		require.Len(t, report.Runs[0].Flows, 1)
		assert.Equal(t, flows.Lessons, report.Runs[0].Flows[0].Flow)
		assert.Len(t, model.requests, 1)
		assert.Equal(t, 0, report.Cases[0].Measured)
	})

	t.Run("no lessons call does not run dream", func(t *testing.T) {
		model := newCannedModel()

		report := runSet(t, 1, []Param{{Key: flows.ParamLessonsMaxCalls, Value: "0"}}, modelsFor(model))

		assert.Len(t, report.Runs[0].Flows, 1)
		assert.Empty(t, model.requests)
	})

	t.Run("a repetition that cannot be set up leaves the others reported", func(t *testing.T) {
		set, err := Parse([]byte(repeatSet))
		require.NoError(t, err)
		settings, err := NewSettings(t.Context(), Overrides{PromptsDir: markerPrompts(t)})
		require.NoError(t, err)
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "run-2"), nil, 0o600))

		report, err := Run(t.Context(), Options{Set: set, Runs: 2, Dir: dir, Settings: settings, Models: modelsFor(newCannedModel())})

		require.NoError(t, err)
		require.Len(t, report.Runs, 2)
		assert.Empty(t, report.Runs[0].NotMeasured)
		assert.Equal(t, 2, report.Runs[1].Number)
		assert.Contains(t, report.Runs[1].NotMeasured, "set up the store failed: ")
		assert.Empty(t, report.Runs[1].Flows)
		assert.Equal(t, 1, report.Cases[1].Measured)
	})

	t.Run("commits are not signed when the global config asks for it", func(t *testing.T) {
		configDir := t.TempDir()
		signer := filepath.Join(configDir, "signer")
		require.NoError(t, os.WriteFile(signer, []byte("#!/usr/bin/env bash\ncat > /dev/null\nprintf -- '-----BEGIN PGP SIGNATURE-----\\nx\\n-----END PGP SIGNATURE-----\\n'\nprintf '\\n[GNUPG:] SIG_CREATED \\n' >&2\n"), 0o700))
		config := filepath.Join(configDir, "gitconfig")
		require.NoError(t, os.WriteFile(config, []byte("[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = "+signer+"\n"), 0o600))
		t.Setenv("GIT_CONFIG_GLOBAL", config)
		set, err := Parse([]byte(repeatSet))
		require.NoError(t, err)
		settings, err := NewSettings(t.Context(), Overrides{PromptsDir: markerPrompts(t)})
		require.NoError(t, err)
		model := newCannedModel()
		model.answers["dream-plan"] = mergePlan
		dir := t.TempDir()

		_, err = Run(t.Context(), Options{Set: set, Runs: 1, Dir: dir, Settings: settings, Models: modelsFor(model)})

		require.NoError(t, err)
		commits := gittest.RunGit(t, filepath.Join(dir, "run-1", "work"), nil, "log", "--format=raw")
		assert.Contains(t, commits, "seed")
		assert.Contains(t, commits, "dream: ")
		assert.NotContains(t, commits, "gpgsig")
	})

	t.Run("a result that cannot be read is not measured", func(t *testing.T) {
		model := newCannedModel()
		models := &MockModels{InFunc: func(dir string) flows.LLM {
			return &flows.MockLLM{RunFunc: func(ctx context.Context, req llm.Request) (string, error) {
				if strings.HasPrefix(req.Prompt, "PROMPT:dream-topics") {
					if err := os.Remove(filepath.Join(dir, "work", ".git", "HEAD")); err != nil {
						return "", err
					}
				}
				return model.run(ctx, req)
			}}
		}}

		report := runSet(t, 1, nil, models)

		assert.Contains(t, report.Runs[0].NotMeasured, "read the result failed: ")
		assert.Len(t, report.Runs[0].Flows, 2)
		assert.Equal(t, 0, report.Cases[0].Measured)
	})

	t.Run("cancelled context is an error", func(t *testing.T) {
		set, err := Parse([]byte(repeatSet))
		require.NoError(t, err)
		settings, err := NewSettings(t.Context(), Overrides{})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err = Run(ctx, Options{Set: set, Runs: 1, Dir: t.TempDir(), Settings: settings, Models: modelsFor(newCannedModel())})

		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("a badly formed dream answer is measured and the step reported", func(t *testing.T) {
		model := newCannedModel()
		model.answers["dream-plan"] = "===MERGE: a.md <= b.md===\nunterminated"

		report := runSet(t, 1, nil, modelsFor(model))

		assert.Empty(t, report.Runs[0].NotMeasured)
		assert.Equal(t, runs.StatusPartial, report.Runs[0].Flows[1].Status)
		assert.Equal(t, []FailedStep{{Flow: flows.Dream, Step: "dream:HOME-made-up", Error: "parse dream plan failed"}}, report.Runs[0].FailedSteps)
		assert.Equal(t, 1, report.Cases[1].Measured)
	})

	t.Run("repetitions are counted apart", func(t *testing.T) {
		good, bad := newCannedModel(), newCannedModel()
		bad.failWith["lessons-extract"] = domain.Error(&domain.UpstreamError{API: "claude", StatusCode: http.StatusBadGateway}, "run claude cli")
		models := &MockModels{InFunc: func(dir string) flows.LLM {
			if filepath.Base(dir) == "run-2" {
				return &flows.MockLLM{RunFunc: bad.run}
			}
			return &flows.MockLLM{RunFunc: good.run}
		}}

		report := runSet(t, 3, nil, models)

		assert.Equal(t, 2, report.Cases[1].Measured)
		assert.Equal(t, 2, report.Cases[1].Passed)
		assert.NotEmpty(t, report.Runs[1].NotMeasured)
	})

	t.Run("prompt and param overrides reach the model", func(t *testing.T) {
		model := newCannedModel()

		runSet(t, 1, []Param{{Key: flows.ParamLessonsModel, Value: "haiku"}}, modelsFor(model))

		require.NotEmpty(t, model.requests)
		assert.Equal(t, "haiku", model.requests[0].Model)
		assert.True(t, strings.HasPrefix(model.requests[0].Prompt, "PROMPT:lessons-extract\n"))
	})
}

func TestNewSettings(t *testing.T) {
	promptDir := func(t *testing.T, name, content string) string {
		t.Helper()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
		return dir
	}

	t.Run("defaults are the production ones", func(t *testing.T) {
		settings, err := NewSettings(t.Context(), Overrides{})

		require.NoError(t, err)
		model, err := settings.Param(t.Context(), flows.ParamLessonsModel)
		require.NoError(t, err)
		assert.Equal(t, "opus", model)
	})

	t.Run("unknown prompt file", func(t *testing.T) {
		_, err := NewSettings(t.Context(), Overrides{PromptsDir: promptDir(t, "made-up.md", "x")})

		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("directory without a prompt", func(t *testing.T) {
		_, err := NewSettings(t.Context(), Overrides{PromptsDir: promptDir(t, "notes.txt", "x")})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing directory", func(t *testing.T) {
		_, err := NewSettings(t.Context(), Overrides{PromptsDir: filepath.Join(t.TempDir(), "none")})

		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("unknown param", func(t *testing.T) {
		_, err := NewSettings(t.Context(), Overrides{Params: []Param{{Key: "made_up", Value: "1"}}})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("invalid param value", func(t *testing.T) {
		_, err := NewSettings(t.Context(), Overrides{Params: []Param{{Key: flows.ParamSynthModel, Value: "gpt"}}})

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestLoginModels(t *testing.T) {
	t.Run("runs the cli of the path in the directory in safe mode", func(t *testing.T) {
		bin := t.TempDir()
		script := "#!/usr/bin/env bash\ncat > /dev/null\nprintf '%s ' \"$@\"\npwd\n"
		require.NoError(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700))
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("HOME", t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		t.Setenv("ANTHROPIC_API_KEY", "")
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)

		out, err := LoginModels{}.In(dir).Run(t.Context(), llm.Request{Model: "sonnet", Prompt: "x"})

		require.NoError(t, err)
		assert.Contains(t, out, "--safe-mode --setting-sources ")
		assert.True(t, strings.HasSuffix(out, dir))
	})
}
