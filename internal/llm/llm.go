package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
)

const (
	defaultBinary    = "claude"
	defaultTimeout   = 10 * time.Minute
	stderrTailSize   = 400
	anthropicEnv     = "ANTHROPIC_API_KEY"
	oauthEnv         = "CLAUDE_CODE_OAUTH_TOKEN"
	noAttachmentsEnv = "CLAUDE_CODE_DISABLE_ATTACHMENTS"
	successSubtype   = "success"
	jsonNull         = "null"
)

//go:generate go tool moq -out llm_mock.go . TokenSource:MockTokenSource
type TokenSource interface {
	ClaudeOAuthToken(ctx context.Context) (string, error)
}

type Request struct {
	Model  string
	Prompt string
	Schema string
}

type Runner struct {
	binary  string
	tokens  TokenSource
	timeout time.Duration
	login   bool
	dir     string
}

type Option func(*Runner)

func WithBinary(path string) Option {
	return func(r *Runner) { r.binary = path }
}

func WithTimeout(d time.Duration) Option {
	return func(r *Runner) { r.timeout = d }
}

func WithLogin(dir string) Option {
	return func(r *Runner) {
		r.login = true
		r.dir = dir
	}
}

func New(tokens TokenSource, opts ...Option) *Runner {
	r := &Runner{binary: defaultBinary, tokens: tokens, timeout: defaultTimeout}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *Runner) Run(ctx context.Context, req Request) (string, error) {
	if os.Getenv(anthropicEnv) != "" {
		return "", domain.WrapError(ErrAnthropicEnvSet)
	}
	if !slices.Contains([]string{"sonnet", "opus", "haiku"}, req.Model) {
		return "", domain.Error(domain.ErrValidation, "unsupported model", slog.String("model", req.Model))
	}
	if req.Prompt == "" {
		return "", domain.Error(domain.ErrValidation, "empty prompt")
	}

	args := []string{"-p", "--model", req.Model, "--no-session-persistence", "--tools", ""}
	var token string
	if r.login {
		args = append(args, "--safe-mode", "--setting-sources", "")
	} else {
		var err error
		token, err = r.tokens.ClaudeOAuthToken(ctx)
		if err != nil {
			return "", domain.Error(err, "load claude oauth token")
		}
		if token == "" {
			return "", domain.Error(domain.ErrValidation, "claude oauth token not configured")
		}
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	if req.Schema != "" {
		args = append(args, "--output-format", "json", "--json-schema", req.Schema)
	}
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Dir = r.dir
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.Env = childEnv(token)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", domain.Error(&domain.UpstreamError{
			API:        "claude",
			StatusCode: http.StatusBadGateway,
			Body:       stderrTail(stderr.String(), token),
		}, "run claude cli", slog.String("cause", err.Error()))
	}

	out := strings.TrimSpace(stdout.String())
	unusable := &domain.UpstreamError{
		API:        "claude",
		StatusCode: http.StatusBadGateway,
		Body:       stderrTail(stderr.String(), token),
	}
	if out == "" {
		return "", domain.Error(unusable, "claude cli returned empty output")
	}
	return answerFrom(out, req.Schema, unusable)
}

func answerFrom(out, schema string, unusable *domain.UpstreamError) (string, error) {
	if schema == "" {
		return out, nil
	}
	var result struct {
		Subtype          string          `json:"subtype"`
		IsError          bool            `json:"is_error"`
		StructuredOutput json.RawMessage `json:"structured_output"`
	}
	err := json.Unmarshal([]byte(out), &result)
	structured := string(result.StructuredOutput)
	if err != nil || result.IsError || result.Subtype != successSubtype || structured == "" || structured == jsonNull {
		return "", domain.Error(unusable, "claude cli returned no structured output",
			slog.String("subtype", result.Subtype), slog.Bool("is_error", result.IsError))
	}
	return structured, nil
}

func childEnv(token string) []string {
	if token == "" {
		env := []string{noAttachmentsEnv + "=1"}
		for _, name := range []string{"HOME", "PATH", "USER", "TMPDIR", "CLAUDE_CONFIG_DIR", "HTTPS_PROXY", "NO_PROXY"} {
			if value, set := os.LookupEnv(name); set {
				env = append(env, name+"="+value)
			}
		}
		return env
	}
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, anthropicEnv+"=") || strings.HasPrefix(kv, oauthEnv+"=") || strings.HasPrefix(kv, noAttachmentsEnv+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, noAttachmentsEnv+"=1")
	return append(env, oauthEnv+"="+token)
}

func stderrTail(stderr, token string) string {
	redacted := stderr
	if token != "" {
		redacted = strings.ReplaceAll(stderr, token, "[redacted]")
	}
	if len(redacted) > stderrTailSize {
		return redacted[len(redacted)-stderrTailSize:]
	}
	return redacted
}
