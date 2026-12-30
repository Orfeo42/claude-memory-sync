package llm_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/llm"
)

const fakeScript = `#!/usr/bin/env bash
FAKE_DIR="$(dirname "$0")"
if [[ -f "$FAKE_DIR/vars" ]]; then source "$FAKE_DIR/vars"; fi
env > "$FAKE_DIR/env"
printf '%s\n' "$@" > "$FAKE_DIR/args"
pwd > "$FAKE_DIR/pwd"
cat > "$FAKE_DIR/stdin"
printf '%s' "${ANTHROPIC_API_KEY-unset}" > "$FAKE_DIR/apikey"
printf '%s' "${CLAUDE_CODE_OAUTH_TOKEN-unset}" > "$FAKE_DIR/token"
printf '%s' "${CLAUDE_CODE_DISABLE_ATTACHMENTS-unset}" > "$FAKE_DIR/noattachments"
if [[ -n "${FAKE_SLEEP:-}" ]]; then exec sleep "$FAKE_SLEEP"; fi
printf '%s' "${FAKE_STDERR:-}" >&2
printf '%s' "${FAKE_STDOUT:-}"
exit "${FAKE_EXIT:-0}"
`

func setup(t *testing.T, token string, opts ...llm.Option) (*llm.Runner, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	require.NoError(t, os.WriteFile(bin, []byte(fakeScript), 0o755))
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("FAKE_STDOUT", "  answer\n")

	tokens := &llm.MockTokenSource{
		ClaudeOAuthTokenFunc: func(context.Context) (string, error) { return token, nil },
	}
	return llm.New(tokens, append([]llm.Option{llm.WithBinary(bin)}, opts...)...), dir
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

func TestRun(t *testing.T) {
	req := llm.Request{Model: "sonnet", Prompt: "hello prompt"}

	t.Run("returns trimmed stdout and passes args and stdin", func(t *testing.T) {
		r, dir := setup(t, "tok-123")

		out, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		assert.Equal(t, "answer", out)
		assert.Equal(t, "-p\n--model\nsonnet\n--no-session-persistence\n--tools\n\n", readFile(t, dir, "args"))
		assert.Equal(t, "hello prompt", readFile(t, dir, "stdin"))
	})

	t.Run("injects token and strips pre-existing credentials", func(t *testing.T) {
		r, dir := setup(t, "tok-123")
		t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "old-token")

		_, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		assert.Equal(t, "tok-123", readFile(t, dir, "token"))
		assert.Equal(t, "unset", readFile(t, dir, "apikey"))
	})

	t.Run("file mentions in a prompt are never expanded", func(t *testing.T) {
		r, dir := setup(t, "tok-123")
		t.Setenv("CLAUDE_CODE_DISABLE_ATTACHMENTS", "0")

		_, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		assert.Equal(t, "1", readFile(t, dir, "noattachments"))
	})

	t.Run("api key set is refused as internal error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("ANTHROPIC_API_KEY", "sk-x")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, llm.ErrAnthropicEnvSet)
		require.ErrorIs(t, err, domain.ErrInternal)
	})

	t.Run("unsupported model is validation error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")

		_, err := r.Run(t.Context(), llm.Request{Model: "gpt", Prompt: "x"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty prompt is validation error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")

		_, err := r.Run(t.Context(), llm.Request{Model: "opus"})

		require.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("token source error is propagated", func(t *testing.T) {
		boom := errors.New("boom")
		tokens := &llm.MockTokenSource{
			ClaudeOAuthTokenFunc: func(context.Context) (string, error) { return "", boom },
		}
		t.Setenv("ANTHROPIC_API_KEY", "")

		_, err := llm.New(tokens).Run(t.Context(), req)

		require.ErrorIs(t, err, boom)
	})

	t.Run("empty token is validation error", func(t *testing.T) {
		r, _ := setup(t, "")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Contains(t, err.Error(), "claude oauth token not configured")
	})

	t.Run("non-zero exit is upstream error with redacted stderr", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_EXIT", "3")
		t.Setenv("FAKE_STDERR", "auth failed for tok-123 end")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Contains(t, err.Error(), "auth failed for [redacted] end")
		assert.NotContains(t, err.Error(), "tok-123")
	})

	t.Run("stderr is limited to last 400 bytes", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_EXIT", "1")
		long := strings.Repeat("aaaa", 100)
		t.Setenv("FAKE_STDERR", "HEAD"+long+"TAIL")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "HEAD")
		assert.Contains(t, err.Error(), "TAIL")
	})

	t.Run("timeout is upstream error", func(t *testing.T) {
		r, _ := setup(t, "tok-123", llm.WithTimeout(100*time.Millisecond))
		t.Setenv("FAKE_SLEEP", "5")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("empty stdout is upstream error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", " \n")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	structured := llm.Request{Model: "sonnet", Prompt: "hello prompt", Schema: `{"type":"object"}`}

	t.Run("schema adds the flags and returns the structured output", func(t *testing.T) {
		r, dir := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", `{"subtype":"success","is_error":false,"result":"ignored","structured_output":{"a":"\"q\" \\ `+"`b`"+`","b":[]}}`+"\n")

		out, err := r.Run(t.Context(), structured)

		require.NoError(t, err)
		assert.JSONEq(t, `{"a":"\"q\" \\ `+"`b`"+`","b":[]}`, out)
		assert.Equal(t, "-p\n--model\nsonnet\n--no-session-persistence\n--tools\n\n--output-format\njson\n--json-schema\n{\"type\":\"object\"}\n", readFile(t, dir, "args"))
		assert.Equal(t, "hello prompt", readFile(t, dir, "stdin"))
	})

	t.Run("schema result marked as an error is upstream error without the answer", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", `{"subtype":"success","is_error":true,"structured_output":{"a":"private answer"}}`)

		_, err := r.Run(t.Context(), structured)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "private answer")
	})

	t.Run("schema result with another subtype is upstream error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", `{"subtype":"error_max_turns","is_error":false,"structured_output":{}}`)

		_, err := r.Run(t.Context(), structured)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("schema result without structured output is upstream error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", `{"subtype":"success","is_error":false,"result":"private answer"}`)

		_, err := r.Run(t.Context(), structured)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "private answer")
	})

	t.Run("schema result with null structured output is upstream error", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", `{"subtype":"success","is_error":false,"structured_output":null}`)

		_, err := r.Run(t.Context(), structured)

		require.ErrorIs(t, err, domain.ErrUpstream)
	})

	t.Run("schema result that is not JSON is upstream error without the answer", func(t *testing.T) {
		r, _ := setup(t, "tok-123")
		t.Setenv("FAKE_STDOUT", "private answer")

		_, err := r.Run(t.Context(), structured)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "private answer")
	})

	login := func(t *testing.T) (*llm.Runner, string, string) {
		t.Helper()
		_, dir := setup(t, "tok-123")
		t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "old-token")
		require.NoError(t, os.WriteFile(filepath.Join(dir, "vars"), []byte("FAKE_STDOUT=answer\n"), 0o600))
		work, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		return llm.New(nil, llm.WithBinary(filepath.Join(dir, "claude")), llm.WithLogin(work)), dir, work
	}
	const loginArgs = "-p\n--model\nsonnet\n--no-session-persistence\n--tools\n\n--safe-mode\n--setting-sources\n\n"

	t.Run("login runs in the directory in safe mode without settings or a token", func(t *testing.T) {
		r, dir, work := login(t)

		out, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		assert.Equal(t, "answer", out)
		assert.Equal(t, loginArgs, readFile(t, dir, "args"))
		assert.Equal(t, work+"\n", readFile(t, dir, "pwd"))
		assert.Equal(t, "unset", readFile(t, dir, "token"))
		assert.Equal(t, "1", readFile(t, dir, "noattachments"))
	})

	t.Run("login passes only the allowed environment", func(t *testing.T) {
		r, dir, _ := login(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("HTTPS_PROXY", "http://proxy.invalid:1")
		t.Setenv("CLAUDE_EFFORT", "max")
		t.Setenv("CLAUDECODE", "1")

		_, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		env := readFile(t, dir, "env")
		assert.Contains(t, env, "HOME="+home+"\n")
		assert.Contains(t, env, "PATH=")
		assert.Contains(t, env, "HTTPS_PROXY=http://proxy.invalid:1\n")
		assert.NotContains(t, env, "CLAUDE_EFFORT")
		assert.NotContains(t, env, "CLAUDECODE=")
		assert.NotContains(t, env, "FAKE_STDOUT=  answer")
		assert.NotContains(t, env, "CLAUDE_CODE_OAUTH_TOKEN")
	})

	t.Run("without login the environment is passed on", func(t *testing.T) {
		r, dir := setup(t, "tok-123")
		t.Setenv("CLAUDE_EFFORT", "max")

		_, err := r.Run(t.Context(), req)

		require.NoError(t, err)
		assert.Contains(t, readFile(t, dir, "env"), "CLAUDE_EFFORT=max\n")
	})

	t.Run("login flags come before the schema flags", func(t *testing.T) {
		r, dir, _ := login(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "vars"),
			[]byte(`FAKE_STDOUT='{"subtype":"success","is_error":false,"structured_output":{}}'`), 0o600))

		_, err := r.Run(t.Context(), llm.Request{Model: "sonnet", Prompt: "x", Schema: `{"type":"object"}`})

		require.NoError(t, err)
		assert.Equal(t, loginArgs+"--output-format\njson\n--json-schema\n{\"type\":\"object\"}\n", readFile(t, dir, "args"))
	})

	t.Run("login stderr is not rewritten", func(t *testing.T) {
		r, dir, _ := login(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "vars"), []byte("FAKE_EXIT=3\nFAKE_STDERR='not logged in'\n"), 0o600))

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Contains(t, err.Error(), "not logged in")
		assert.NotContains(t, err.Error(), "[redacted]")
	})

	t.Run("login still refuses a set api key", func(t *testing.T) {
		r, _, _ := login(t)
		t.Setenv("ANTHROPIC_API_KEY", "sk-x")

		_, err := r.Run(t.Context(), req)

		require.ErrorIs(t, err, llm.ErrAnthropicEnvSet)
	})
}
