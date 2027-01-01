package sessionextract_test

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/claudelog"
)

func encode(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}

func userLine(t *testing.T, uuid string, content any) string {
	t.Helper()
	return encode(t, map[string]any{"type": "user", "uuid": uuid, "timestamp": stamp, "message": map[string]any{"content": content}})
}

func assistantLine(t *testing.T, uuid string, blocks ...any) string {
	t.Helper()
	return encode(t, map[string]any{"type": "assistant", "uuid": uuid, "timestamp": stamp, "message": map[string]any{"content": blocks}})
}

func useLine(t *testing.T, id, name string, input map[string]any) string {
	t.Helper()
	return assistantLine(t, "a-"+id, map[string]any{"type": "tool_use", "id": id, "name": name, "input": input})
}

func resultLine(t *testing.T, id string, content any) string {
	t.Helper()
	return userLine(t, "r-"+id, []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": content}})
}

const stamp = "2026-12-01T10:00:00.000Z"

func claude() sessionextract.Reader {
	return claudelog.New("-home-alice")
}

func read(t *testing.T, known []string, lines ...string) sessionextract.Extract {
	t.Helper()
	extractor, err := sessionextract.New(known)
	require.NoError(t, err)
	got, err := extractor.Read(claude(), strings.NewReader(strings.Join(lines, "\n")+"\n"))
	require.NoError(t, err)
	return got
}

type otherTool struct {
	events []sessionextract.Event
	skips  []sessionextract.SkipReason
	err    error
}

func (o otherTool) Tool() string {
	return "other"
}

func (o otherTool) Logs(_ string) ([]sessionextract.Log, error) {
	return nil, nil
}

func (o otherTool) Read(_ io.Reader, sink sessionextract.Sink) error {
	for _, event := range o.events {
		sink.Event(event)
	}
	for _, reason := range o.skips {
		sink.Skip(reason)
	}
	return o.err
}

func readOther(t *testing.T, reader otherTool) sessionextract.Extract {
	t.Helper()
	extractor, err := sessionextract.New(nil)
	require.NoError(t, err)
	got, err := extractor.Read(reader, strings.NewReader(""))
	require.NoError(t, err)
	return got
}

func texts(extract sessionextract.Extract) []string {
	out := make([]string, 0, len(extract.Entries))
	for _, e := range extract.Entries {
		out = append(out, e.Text)
	}
	return out
}

func assertSensitiveOutput(t *testing.T, command string) {
	t.Helper()
	got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "some output"))

	assert.Equal(t, []string{command}, texts(got))
	assert.Equal(t, 1, got.Stats.DroppedSensitive)
}

func assertPlainOutput(t *testing.T, command string) {
	t.Helper()
	got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "some output"))

	assert.Equal(t, []string{command, "some output"}, texts(got))
	assert.Zero(t, got.Stats.DroppedSensitive)
}

func TestRead(t *testing.T) {
	password := "Zq8vN3kL" + "p2Xr7Tb9"

	t.Run("skips empty tool results", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "true"}), resultLine(t, "1", ""))

		assert.Equal(t, []string{"true"}, texts(got))
		assert.Zero(t, got.Stats.DroppedSensitive)
	})

	t.Run("reuses an extractor without carrying state", func(t *testing.T) {
		extractor, err := sessionextract.New(nil)
		require.NoError(t, err)
		first := useLine(t, "1", "Bash", map[string]any{"command": "ls"}) + "\n"
		second := resultLine(t, "1", "output") + "\n" + userLine(t, "a-1", "same uuid") + "\n"

		_, err = extractor.Read(claude(), strings.NewReader(first))
		require.NoError(t, err)
		got, err := extractor.Read(claude(), strings.NewReader(second))
		require.NoError(t, err)

		assert.Equal(t, []string{"same uuid"}, texts(got))
		assert.Equal(t, sessionextract.Stats{Entries: 1, DroppedSensitive: 1}, got.Stats)
	})

	t.Run("drops output of an unknown tool call", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "missing", "output"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, 1, got.Stats.DroppedSensitive)
	})

	t.Run("drops kubectl secret output and keeps the call", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl get secret -n alpha-project db -o yaml")
	})

	t.Run("drops kubectl secrets output with leading output flag", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl --output=json get secrets")
	})

	t.Run("drops secret output of a kubectl shell alias", func(t *testing.T) {
		assertSensitiveOutput(t, "kc -n alpha-project get secret db -o yaml")
	})

	t.Run("drops secret output when listed with other kinds", func(t *testing.T) {
		assertSensitiveOutput(t, "kubectl get configmap,secret -o yaml")
	})

	t.Run("keeps kubectl secret listing", func(t *testing.T) {
		assertPlainOutput(t, "kubectl get secrets")
	})

	t.Run("drops vault output", func(t *testing.T) {
		assertSensitiveOutput(t, "cd /x && bao kv get kv/alpha-project")
	})

	t.Run("drops secret helper output", func(t *testing.T) {
		assertSensitiveOutput(t, "get-secret alpha")
	})

	t.Run("drops secret-tool output", func(t *testing.T) {
		assertSensitiveOutput(t, "secret-tool lookup a b")
	})

	t.Run("drops printenv output", func(t *testing.T) {
		assertSensitiveOutput(t, "printenv HOME")
	})

	t.Run("drops bare env output", func(t *testing.T) {
		assertSensitiveOutput(t, "env")
	})

	t.Run("drops piped env output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker exec app env | sort")
	})

	t.Run("keeps env used to set a variable", func(t *testing.T) {
		assertPlainOutput(t, "env LANG=C sort file")
	})

	t.Run("drops output of reading an env file", func(t *testing.T) {
		assertSensitiveOutput(t, "true; grep -E 'a|b' deploy/.env.local")
	})

	t.Run("keeps output of reading an example env file", func(t *testing.T) {
		assertPlainOutput(t, "cat .env.example")
	})

	t.Run("drops sops decrypt output", func(t *testing.T) {
		assertSensitiveOutput(t, "sops --decrypt values.yaml")
	})

	t.Run("drops openssl key output", func(t *testing.T) {
		assertSensitiveOutput(t, "openssl rand -hex 32")
	})

	t.Run("drops base64 decode output", func(t *testing.T) {
		assertSensitiveOutput(t, "echo abc | base64 -d")
	})

	t.Run("drops age key output", func(t *testing.T) {
		assertSensitiveOutput(t, "age-keygen")
	})

	t.Run("drops gh token output", func(t *testing.T) {
		assertSensitiveOutput(t, "gh auth token")
	})

	t.Run("drops docker inspect output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker inspect app")
	})

	t.Run("drops compose config output", func(t *testing.T) {
		assertSensitiveOutput(t, "docker compose -f compose.yaml config")
	})

	t.Run("drops a write to an env file entirely", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Write", map[string]any{"file_path": "/x/.env", "content": "A=1"}), resultLine(t, "1", "written"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, 2, got.Stats.DroppedSensitive)
	})

	t.Run("keeps a write to an example env file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Write", map[string]any{"file_path": "/x/.env.example", "content": "A=1"}))

		assert.Len(t, got.Entries, 1)
	})

	t.Run("drops a search in a key file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Grep", map[string]any{"path": "certs/tls.key", "pattern": "A"}))

		assert.Empty(t, got.Entries)
	})

	t.Run("drops a notebook secret file", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "NotebookEdit", map[string]any{"notebook_path": "/home/alice/.ssh/id_ed25519"}))

		assert.Empty(t, got.Entries)
	})

	t.Run("keeps a public ssh key", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Read", map[string]any{"file_path": "/home/alice/.ssh/id_ed25519.pub"}))

		assert.Len(t, got.Entries, 1)
	})

	t.Run("replaces known values longest first", func(t *testing.T) {
		long := "orchid-" + "lantern-meadow"
		short := "orchid-" + "lantern"

		got := read(t, []string{short, "  " + long + "\n"}, userLine(t, "u1", "a "+long+" b "+short))

		assert.Equal(t, []string{"a " + githook.RedactedMarker + " b " + githook.RedactedMarker}, texts(got))
		assert.Equal(t, 1, got.Stats.Redacted)
	})

	t.Run("ignores short known values", func(t *testing.T) {
		got := read(t, []string{" alice  "}, userLine(t, "u1", "alice"))

		assert.Equal(t, []string{"alice"}, texts(got))
		assert.Zero(t, got.Stats.Redacted)
	})

	t.Run("redacts patterns", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "password: "+password))

		assert.Equal(t, []string{"password: " + githook.RedactedMarker}, texts(got))
		assert.Equal(t, 1, got.Stats.Redacted)
	})

	t.Run("drops an entry gitleaks still flags", func(t *testing.T) {
		leftover := "hooks.slack.com/services/" + "OrchidLantern/MeadowHarbor/CopperWillowSummit"

		got := read(t, nil, userLine(t, "u1", "use "+leftover+" now"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, sessionextract.Stats{DroppedSuspicious: 1}, got.Stats)
	})

	t.Run("keeps long text complete", func(t *testing.T) {
		text := strings.Repeat("é", 2500) + strings.Repeat("a", 700) + strings.Repeat("ü", 1500)

		got := read(t, nil, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.Zero(t, got.Entries[0].Cut)
		assert.Equal(t, text, got.Entries[0].Text)
	})

	t.Run("redacts a secret in the middle of a long text", func(t *testing.T) {
		head := strings.Repeat("a ", 2000)
		tail := strings.Repeat(" b", 3000)

		got := read(t, nil, userLine(t, "u1", head+"password: "+password+"\n"+tail))

		require.Len(t, got.Entries, 1)
		assert.Zero(t, got.Entries[0].Cut)
		assert.Equal(t, head+"password: "+githook.RedactedMarker+"\n"+tail, got.Entries[0].Text)
	})

	t.Run("removes a known value in the middle of a long text", func(t *testing.T) {
		known := "orchid-" + "lantern-meadow"
		head := strings.Repeat("a ", 2000)
		tail := strings.Repeat(" b", 3000)

		got := read(t, []string{known}, userLine(t, "u1", head+known+tail))

		require.Len(t, got.Entries, 1)
		assert.Zero(t, got.Entries[0].Cut)
		assert.Equal(t, head+githook.RedactedMarker+tail, got.Entries[0].Text)
	})
}

func TestFitOneCall(t *testing.T) {
	t.Run("keeps a short text", func(t *testing.T) {
		assert.Equal(t, "use the other port", sessionextract.FitOneCall("use the other port"))
	})

	t.Run("keeps a text of exactly the limit", func(t *testing.T) {
		text := strings.Repeat("é", 400_000)

		assert.Equal(t, text, sessionextract.FitOneCall(text))
	})

	t.Run("cuts a longer text on rune boundaries", func(t *testing.T) {
		text := strings.Repeat("é", 250_000) + strings.Repeat("a", 700) + strings.Repeat("ü", 150_000)

		got := sessionextract.FitOneCall(text)

		assert.Equal(t, strings.Repeat("é", 250_000)+"\n[... 700 characters cut ...]\n"+strings.Repeat("ü", 150_000), got)
		assert.True(t, utf8.ValidString(got))
	})
}

func outputDrop(t *testing.T, name string, input map[string]any) []sessionextract.Drop {
	t.Helper()
	got := read(t, nil, useLine(t, "1", name, input), resultLine(t, "1", "some output"))
	return got.Dropped
}

func assertReason(t *testing.T, command, reason string) {
	t.Helper()
	dropped := outputDrop(t, "Bash", map[string]any{"command": command})

	require.Len(t, dropped, 1)
	assert.Equal(t, reason, dropped[0].Reason)
	assert.Equal(t, command, dropped[0].Call)
	assert.Equal(t, sessionextract.KindToolOutput, dropped[0].Kind)
}

func TestReadSecretSources(t *testing.T) {
	t.Run("secret file read by any program", func(t *testing.T) {
		assertReason(t, "python3 load.py --config=.env", sessionextract.ReasonSecretFile)
	})

	t.Run("secret file after a revision colon", func(t *testing.T) {
		assertReason(t, "git show HEAD:.env", sessionextract.ReasonSecretFile)
	})

	t.Run("env glob", func(t *testing.T) {
		assertReason(t, "cp deploy/.env* /tmp/x", sessionextract.ReasonSecretFile)
	})

	t.Run("envrc", func(t *testing.T) {
		assertReason(t, "source .envrc", sessionextract.ReasonSecretFile)
	})

	t.Run("aws directory", func(t *testing.T) {
		assertReason(t, "cp ~/.aws/config /tmp/x", sessionextract.ReasonSecretFile)
	})

	t.Run("kube config", func(t *testing.T) {
		assertReason(t, "nl ~/.kube/config", sessionextract.ReasonSecretFile)
	})

	t.Run("docker config", func(t *testing.T) {
		assertReason(t, "jq . ~/.docker/config.json", sessionextract.ReasonSecretFile)
	})

	t.Run("git credentials", func(t *testing.T) {
		assertReason(t, "xxd ~/.git-credentials", sessionextract.ReasonSecretFile)
	})

	t.Run("code property is not a file", func(t *testing.T) {
		assertPlainOutput(t, "grep -rn 'process.env\\|import.meta.env' src")
	})

	t.Run("jq field is not a key file", func(t *testing.T) {
		assertPlainOutput(t, "jq -r .key data.json")
	})

	t.Run("pattern field is not checked", func(t *testing.T) {
		assert.Empty(t, outputDrop(t, "Grep", map[string]any{"pattern": ".env", "path": "src"}))
	})

	t.Run("glob field is checked", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Grep", map[string]any{"pattern": "A", "glob": "**/*.env"}))

		require.Len(t, got.Dropped, 1)
		assert.Equal(t, sessionextract.KindToolCall, got.Dropped[0].Kind)
		assert.Equal(t, "**/*.env", got.Dropped[0].Call)
	})

	t.Run("vault program after a path", func(t *testing.T) {
		assertReason(t, "cd x && /usr/bin/vault list kv", sessionextract.ReasonSecretStore)
	})

	t.Run("sops in a substitution", func(t *testing.T) {
		assertReason(t, "echo $(sops values.yaml)", sessionextract.ReasonSecretStore)
	})

	t.Run("vault directory is not the store", func(t *testing.T) {
		assertPlainOutput(t, "ls vault/ && grep vault README.md")
	})

	t.Run("op read", func(t *testing.T) {
		assertReason(t, "op read op://a/b", sessionextract.ReasonSecretStore)
	})

	t.Run("pass show", func(t *testing.T) {
		assertReason(t, "pass show alpha", sessionextract.ReasonSecretStore)
	})

	t.Run("kubectl alias with template", func(t *testing.T) {
		assertReason(t, "k get secrets --template='{{.data}}'", sessionextract.ReasonSecretStore)
	})

	t.Run("kubectl describe is kept", func(t *testing.T) {
		assertPlainOutput(t, "kubectl describe secret db")
	})

	t.Run("raw kube config view", func(t *testing.T) {
		assertReason(t, "kubectl config view --raw", sessionextract.ReasonSecretStore)
	})

	t.Run("plain kube config view is kept", func(t *testing.T) {
		assertPlainOutput(t, "kubectl config view")
	})

	t.Run("tofu output", func(t *testing.T) {
		assertReason(t, "tofu output -json", sessionextract.ReasonSecretStore)
	})

	t.Run("gcloud token", func(t *testing.T) {
		assertReason(t, "gcloud auth print-access-token", sessionextract.ReasonSecretStore)
	})

	t.Run("podman inspect", func(t *testing.T) {
		assertReason(t, "podman inspect app", sessionextract.ReasonSecretStore)
	})

	t.Run("env without a command", func(t *testing.T) {
		assertReason(t, "env -u HOME", sessionextract.ReasonEnvironment)
	})

	t.Run("env over ssh", func(t *testing.T) {
		assertReason(t, "ssh host 'env'", sessionextract.ReasonEnvironment)
	})

	t.Run("bare set", func(t *testing.T) {
		assertReason(t, "set | grep A", sessionextract.ReasonEnvironment)
	})

	t.Run("export listing", func(t *testing.T) {
		assertReason(t, "export -p", sessionextract.ReasonEnvironment)
	})

	t.Run("declare listing", func(t *testing.T) {
		assertReason(t, "declare -x", sessionextract.ReasonEnvironment)
	})

	t.Run("process environ", func(t *testing.T) {
		assertReason(t, "tr '\\0' '\\n' < /proc/1/environ", sessionextract.ReasonEnvironment)
	})

	t.Run("service manager environment", func(t *testing.T) {
		assertReason(t, "systemctl --user show-environment", sessionextract.ReasonEnvironment)
	})

	t.Run("virtualenv named env is kept", func(t *testing.T) {
		assertPlainOutput(t, "python -m venv env")
	})

	t.Run("go env is kept", func(t *testing.T) {
		assertPlainOutput(t, "go env")
	})

	t.Run("shell options are kept", func(t *testing.T) {
		assertPlainOutput(t, "set -e; export X=y; grep \"env\" README.md")
	})
}

func TestReadRandomValues(t *testing.T) {
	value := "Zq8vN3kL" + "p2Xr7Tb9"

	t.Run("removes a value printed bare by a dropped command and used later", func(t *testing.T) {
		got := read(t, nil,
			useLine(t, "1", "Bash", map[string]any{"command": "printenv"}),
			resultLine(t, "1", value),
			useLine(t, "2", "Bash", map[string]any{"command": "login " + value}),
		)

		assert.Equal(t, []string{"printenv", "login " + githook.RedactedMarker}, texts(got))
	})

	t.Run("removes a value from a copy of a secret file read later", func(t *testing.T) {
		got := read(t, nil,
			useLine(t, "1", "Bash", map[string]any{"command": "cp .env /tmp/copy"}),
			useLine(t, "2", "Bash", map[string]any{"command": "cat /tmp/copy"}),
			resultLine(t, "2", value),
		)

		assert.Equal(t, []string{"cp .env /tmp/copy", "cat /tmp/copy", githook.RedactedMarker}, texts(got))
	})

	t.Run("removes the value of a named manifest variable", func(t *testing.T) {
		got := read(t, nil,
			useLine(t, "1", "Bash", map[string]any{"command": "cat deploy.yaml"}),
			resultLine(t, "1", "- name: DB_PASSWORD\n  value: "+value),
		)

		assert.Equal(t, []string{"cat deploy.yaml", "- name: DB_PASSWORD\n  value: " + githook.RedactedMarker}, texts(got))
	})

	t.Run("removes a value written to the secret store", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "bao kv put kv/alpha-project value=" + value}))

		assert.Equal(t, []string{"bao kv put kv/alpha-project value=" + githook.RedactedMarker}, texts(got))
	})
}

func readFrom(t *testing.T, extractor *sessionextract.Extractor, log string, from int) sessionextract.Extract {
	t.Helper()
	got, err := extractor.ReadFrom(claude(), strings.NewReader(log), int64(from))
	require.NoError(t, err)
	return got
}

func TestReadFrom(t *testing.T) {
	extractor, err := sessionextract.New(nil)
	require.NoError(t, err)
	password := "Zq8vN3kL" + "p2Xr7Tb9"
	before := []string{
		userLine(t, "u1", "password="+password),
		useLine(t, "plain", "Bash", map[string]any{"command": "ls alpha-project"}),
		useLine(t, "secret", "Bash", map[string]any{"command": "printenv"}),
		useLine(t, "file", "Read", map[string]any{"file_path": "/x/.env"}),
	}
	after := []string{
		assistantLine(t, "a1", map[string]any{"type": "text", "text": "password=" + password}),
		resultLine(t, "plain", "one two"),
		resultLine(t, "secret", "HOME=/home/alice"),
		resultLine(t, "file", "three"),
		useLine(t, "failed", "Bash", map[string]any{"command": "false"}),
		userLine(t, "r-failed", []any{map[string]any{"type": "tool_result", "tool_use_id": "failed", "content": "boom", "is_error": true}}),
	}
	head := strings.Join(before, "\n") + "\n"
	log := head + strings.Join(after, "\n") + "\n"
	whole, err := extractor.Read(claude(), strings.NewReader(log))
	require.NoError(t, err)

	t.Run("from zero equals read", func(t *testing.T) {
		assert.Equal(t, whole, readFrom(t, extractor, log, 0))
	})

	t.Run("continues the entries of the part before every line boundary", func(t *testing.T) {
		for end := 0; end <= len(log); end++ {
			if end > 0 && log[end-1] != '\n' {
				continue
			}
			first, err := extractor.Read(claude(), strings.NewReader(log[:end]))
			require.NoError(t, err)
			rest := readFrom(t, extractor, log, end)

			assert.Equal(t, whole.Entries, append(first.Entries, rest.Entries...), "boundary %d", end)
			assert.Equal(t, whole.Dropped, append(first.Dropped, rest.Dropped...), "boundary %d", end)
		}
	})

	t.Run("returns and counts nothing from before the position", func(t *testing.T) {
		got := readFrom(t, extractor, head, len(head))

		assert.Empty(t, got.Entries)
		assert.Empty(t, got.Dropped)
		assert.Equal(t, sessionextract.Stats{}, got.Stats)
	})

	t.Run("finds the call of an output and continues its number", func(t *testing.T) {
		got := readFrom(t, extractor, log, len(head))

		require.Len(t, got.Entries, 4)
		assert.Equal(t, "one two", got.Entries[1].Text)
		assert.Equal(t, sessionextract.ToolShell, got.Entries[1].Tool)
		assert.Equal(t, 1, got.Entries[1].Call)
		assert.Equal(t, 4, got.Entries[2].Call)
		assert.True(t, got.Entries[3].Failed)
	})

	t.Run("leaves out the output of a secret call from before the position", func(t *testing.T) {
		got := readFrom(t, extractor, log, len(head))

		require.Len(t, got.Dropped, 2)
		assert.Equal(t, sessionextract.ReasonEnvironment, got.Dropped[0].Reason)
		assert.Equal(t, sessionextract.ReasonSecretFile, got.Dropped[1].Reason)
		assert.Equal(t, 2, got.Stats.DroppedSensitive)
		assert.Equal(t, 1, got.Stats.Redacted)
	})

	t.Run("counts skipped lines of the whole log", func(t *testing.T) {
		skipped := "{not json\n"

		got := readFrom(t, extractor, skipped+log, len(skipped)+len(head))

		assert.Equal(t, 1, got.Stats.SkippedUnreadable)
	})
}

func TestReadOtherTool(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("turns events into entries", func(t *testing.T) {
		got := readOther(t, otherTool{events: []sessionextract.Event{
			{Time: at, Kind: sessionextract.KindUser, Text: "hello"},
			{Time: at, Kind: sessionextract.KindAssistant, Text: "hi alice"},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, CallID: "1", Command: "ls", Text: "ls"},
			{Time: at, Kind: sessionextract.KindToolOutput, CallID: "1", Text: "no such file", Failed: true},
		}})

		assert.Equal(t, []sessionextract.Entry{
			{Time: at, Kind: sessionextract.KindUser, Text: "hello"},
			{Time: at, Kind: sessionextract.KindAssistant, Text: "hi alice"},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: "ls", Call: 1},
			{Time: at, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: "no such file", Failed: true, Call: 1},
		}, got.Entries)
		assert.Equal(t, sessionextract.Stats{Entries: 4}, got.Stats)
	})

	t.Run("numbers every call and puts the number on its output", func(t *testing.T) {
		got := readOther(t, otherTool{events: []sessionextract.Event{
			{Time: at, Kind: sessionextract.KindToolCall, Tool: "open", CallID: "a", Paths: []string{"/x/.env"}, Text: "path: /x/.env"},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, CallID: "b", Command: "ls", Text: "ls"},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Command: "pwd", Text: "pwd"},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, CallID: "c", Command: "make", Text: "make"},
			{Time: at, Kind: sessionextract.KindToolOutput, CallID: "c", Text: "made"},
			{Time: at, Kind: sessionextract.KindToolOutput, CallID: "b", Text: "listed"},
		}})

		assert.Equal(t, []sessionextract.Entry{
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: "ls", Call: 2},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: "pwd", Call: 3},
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, Text: "make", Call: 4},
			{Time: at, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: "made", Call: 4},
			{Time: at, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Text: "listed", Call: 2},
		}, got.Entries)
	})

	t.Run("applies the secret rules to the command of an event", func(t *testing.T) {
		got := readOther(t, otherTool{events: []sessionextract.Event{
			{Time: at, Kind: sessionextract.KindToolCall, Tool: sessionextract.ToolShell, CallID: "1", Command: "printenv", Text: "printenv"},
			{Time: at, Kind: sessionextract.KindToolOutput, CallID: "1", Text: "A=1", Failed: true},
		}})

		assert.Equal(t, []string{"printenv"}, texts(got))
		assert.Equal(t, []sessionextract.Drop{
			{Time: at, Kind: sessionextract.KindToolOutput, Tool: sessionextract.ToolShell, Reason: sessionextract.ReasonEnvironment, Call: "printenv"},
		}, got.Dropped)
	})

	t.Run("drops a call that names a secret file in its paths", func(t *testing.T) {
		got := readOther(t, otherTool{events: []sessionextract.Event{
			{Time: at, Kind: sessionextract.KindToolCall, Tool: "open", CallID: "1", Paths: []string{"/x/.env"}, Text: "path: /x/.env"},
		}})

		assert.Empty(t, got.Entries)
		assert.Equal(t, 1, got.Stats.DroppedSensitive)
	})

	t.Run("counts every skip reason", func(t *testing.T) {
		got := readOther(t, otherTool{skips: []sessionextract.SkipReason{
			sessionextract.SkipOversize,
			sessionextract.SkipUnreadable, sessionextract.SkipUnreadable,
			sessionextract.SkipHeadless, sessionextract.SkipHeadless, sessionextract.SkipHeadless,
		}})

		assert.Equal(t, sessionextract.Stats{SkippedOversize: 1, SkippedUnreadable: 2, SkippedHeadless: 3}, got.Stats)
	})

	t.Run("returns the error of the reader without an extract", func(t *testing.T) {
		extractor, err := sessionextract.New(nil)
		require.NoError(t, err)
		reader := otherTool{events: []sessionextract.Event{{Kind: sessionextract.KindUser, Text: "hello"}}, err: domain.ErrInternal}

		got, err := extractor.Read(reader, strings.NewReader(""))

		require.ErrorIs(t, err, domain.ErrInternal)
		assert.Equal(t, sessionextract.Extract{}, got)
	})
}

func TestReadInjectedText(t *testing.T) {
	t.Run("skips output that is only a reminder", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "1", "<system-reminder>noise</system-reminder>\n"))

		assert.Empty(t, got.Entries)
		assert.Empty(t, got.Dropped)
	})
}

func TestReadDropped(t *testing.T) {
	t.Run("is empty and not nil without drops", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "hello"))

		assert.NotNil(t, got.Dropped)
		assert.Empty(t, got.Dropped)
	})

	t.Run("records the call and output of a secret file without its content", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Write", map[string]any{"file_path": "/x/.env", "content": "A=1"}), resultLine(t, "1", "written"))

		at, err := time.Parse(time.RFC3339, stamp)
		require.NoError(t, err)
		assert.Equal(t, []sessionextract.Drop{
			{Time: at, Kind: sessionextract.KindToolCall, Tool: "Write", Reason: sessionextract.ReasonSecretFile, Call: "/x/.env"},
			{Time: at, Kind: sessionextract.KindToolOutput, Tool: "Write", Reason: sessionextract.ReasonSecretFile, Call: "/x/.env"},
		}, got.Dropped)
	})

	t.Run("records an unknown call", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "missing", "output"))

		require.Len(t, got.Dropped, 1)
		assert.Equal(t, sessionextract.ReasonUnknownCall, got.Dropped[0].Reason)
		assert.Empty(t, got.Dropped[0].Call)
	})

	t.Run("cuts and cleans the call", func(t *testing.T) {
		known := "orchid-" + "lantern"
		command := "printenv " + known + strings.Repeat(" é", 200)

		got := read(t, []string{known}, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "x"))

		require.Len(t, got.Dropped, 1)
		assert.Equal(t, sessionextract.MaxCallRunes, utf8.RuneCountInString(got.Dropped[0].Call))
		assert.NotContains(t, got.Dropped[0].Call, known)
	})

	t.Run("names the gitleaks rule and the call of the output", func(t *testing.T) {
		leftover := "hooks.slack.com/services/" + "OrchidLantern/MeadowHarbor/CopperWillowSummit"

		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "ls"}), resultLine(t, "1", "use "+leftover+" now"))

		require.Len(t, got.Dropped, 1)
		assert.Contains(t, got.Dropped[0].Reason, "gitleaks: ")
		assert.Equal(t, "ls", got.Dropped[0].Call)
	})

	t.Run("leaves the call empty when gitleaks drops the call itself", func(t *testing.T) {
		leftover := "hooks.slack.com/services/" + "OrchidLantern/MeadowHarbor/CopperWillowSummit"

		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "use " + leftover}))

		require.Len(t, got.Dropped, 1)
		assert.Empty(t, got.Dropped[0].Call)
	})
}

func TestKnownSecrets(t *testing.T) {
	t.Run("counts the accepted values", func(t *testing.T) {
		extractor, err := sessionextract.New([]string{"orchid-" + "lantern", " alice ", ""})
		require.NoError(t, err)

		assert.Equal(t, 1, extractor.KnownSecrets())
	})
}
