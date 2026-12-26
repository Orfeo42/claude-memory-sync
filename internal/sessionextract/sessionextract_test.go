package sessionextract

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/githook"
	"claude-memory-sync/internal/jsonl"
)

const stamp = "2026-12-01T10:00:00.000Z"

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

func textBlock(text string) map[string]any {
	return map[string]any{"type": "text", "text": text}
}

func useLine(t *testing.T, id, name string, input map[string]any) string {
	t.Helper()
	return assistantLine(t, "a-"+id, map[string]any{"type": "tool_use", "id": id, "name": name, "input": input})
}

func resultLine(t *testing.T, id string, content any) string {
	t.Helper()
	return userLine(t, "r-"+id, []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": content}})
}

func read(t *testing.T, known []string, lines ...string) Extract {
	t.Helper()
	extractor, err := New(known)
	require.NoError(t, err)
	got, err := extractor.Read(nil, strings.NewReader(strings.Join(lines, "\n") + "\n"))
	require.NoError(t, err)
	return got
}

func texts(extract Extract) []string {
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

	t.Run("maps user, assistant, tool call and tool output records in order", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "hello"),
			assistantLine(t, "a1", map[string]any{"type": "thinking", "thinking": "hidden"}, textBlock("hi alice")),
			useLine(t, "t1", "Bash", map[string]any{"command": "ls alpha-project", "description": "list"}),
			resultLine(t, "t1", []any{textBlock("one"), map[string]any{"type": "image"}, textBlock("two")}),
		)

		at, err := time.Parse(time.RFC3339, stamp)
		require.NoError(t, err)
		assert.Equal(t, []Entry{
			{Time: at, Kind: KindUser, Text: "hello"},
			{Time: at, Kind: KindAssistant, Text: "hi alice"},
			{Time: at, Kind: KindToolCall, Tool: "Bash", Text: "ls alpha-project"},
			{Time: at, Kind: KindToolOutput, Tool: "Bash", Text: "one\ntwo"},
		}, got.Entries)
		assert.Equal(t, Stats{Entries: 4}, got.Stats)
	})

	t.Run("takes user text blocks", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", []any{textBlock("first"), textBlock("second")}))

		assert.Equal(t, []string{"first", "second"}, texts(got))
	})

	t.Run("lists tool input fields sorted by name without a command", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Edit", map[string]any{"new": "b c", "count": 2, "all": []any{"x", true}}))

		assert.Equal(t, []string{"all: [\"x\",true]\ncount: 2\nnew: b c"}, texts(got))
	})

	t.Run("skips empty tool results", func(t *testing.T) {
		got := read(t, nil, useLine(t, "1", "Bash", map[string]any{"command": "true"}), resultLine(t, "1", ""))

		assert.Equal(t, []string{"true"}, texts(got))
		assert.Zero(t, got.Stats.DroppedSensitive)
	})

	t.Run("skips meta user records", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "user", "isMeta": true, "timestamp": stamp, "message": map[string]any{"content": "meta"}})

		assert.Empty(t, read(t, nil, line).Entries)
	})

	t.Run("ignores api-request-blob and other types", func(t *testing.T) {
		blob := encode(t, map[string]any{"type": "api-request-blob", "timestamp": stamp, "message": map[string]any{"content": "repeated"}})
		summary := encode(t, map[string]any{"type": "summary", "timestamp": stamp, "message": map[string]any{"content": "summary"}})

		assert.Empty(t, read(t, nil, blob, summary).Entries)
	})

	t.Run("removes system reminders", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "<system-reminder>\nnoise\n</system-reminder>\nkeep<system-reminder>more</system-reminder>"),
			userLine(t, "u2", "<system-reminder>only</system-reminder>"),
		)

		assert.Equal(t, []string{"keep"}, texts(got))
	})

	t.Run("skips injected user text", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "<task-notification>x"),
			userLine(t, "u2", "<agent-message from=\"b\">x"),
			userLine(t, "u3", "<command-name>/clear</command-name>"),
			userLine(t, "u4", "<local-command-stdout>x"),
			userLine(t, "u5", "<bash-stdout>x"),
			userLine(t, "u6", "<bash-stderr>x"),
		)

		assert.Empty(t, got.Entries)
	})

	t.Run("takes a queued human message", func(t *testing.T) {
		plain := encode(t, map[string]any{"type": "attachment", "uuid": "q1", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "also this", "origin": map[string]any{"kind": "human"}}})
		blocks := encode(t, map[string]any{"type": "attachment", "uuid": "q2", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": []any{textBlock("and"), textBlock("that")}, "origin": map[string]any{"kind": "human"}}})

		got := read(t, nil, plain, blocks)

		assert.Equal(t, []string{"also this", "and\nthat"}, texts(got))
		assert.Equal(t, KindUser, got.Entries[0].Kind)
	})

	t.Run("skips queued messages not from a human", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "attachment", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": "done", "origin": map[string]any{"kind": "task"}}})

		assert.Empty(t, read(t, nil, line).Entries)
	})

	t.Run("emits each uuid once", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "once"), userLine(t, "u1", "once"))

		assert.Equal(t, []string{"once"}, texts(got))
	})

	t.Run("skips invalid, timestampless and oversize lines", func(t *testing.T) {
		got := read(t, nil,
			userLine(t, "u1", "before"),
			"{not json",
			`{"type":"user","message":{"content":"no time"}}`,
			userLine(t, "u2", strings.Repeat("x", jsonl.MaxLineBytes)),
			userLine(t, "u3", "after"),
		)

		assert.Equal(t, []string{"before", "after"}, texts(got))
	})

	t.Run("reuses an extractor without carrying state", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)
		first := useLine(t, "1", "Bash", map[string]any{"command": "ls"}) + "\n"
		second := resultLine(t, "1", "output") + "\n" + userLine(t, "a-1", "same uuid") + "\n"

		_, err = extractor.Read(nil, strings.NewReader(first))
		require.NoError(t, err)
		got, err := extractor.Read(nil, strings.NewReader(second))
		require.NoError(t, err)

		assert.Equal(t, []string{"same uuid"}, texts(got))
		assert.Equal(t, Stats{Entries: 1, DroppedSensitive: 1}, got.Stats)
	})

	t.Run("keeps the cause of a read failure", func(t *testing.T) {
		extractor, err := New(nil)
		require.NoError(t, err)

		_, err = extractor.Read(nil, iotest.ErrReader(errors.New("disk gone")))

		require.ErrorIs(t, err, domain.ErrInternal)
		attrs := domain.ErrorAttrs(err)
		require.NotEmpty(t, attrs)
		assert.Equal(t, "disk gone", attrs[0].Value.String())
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
		assert.Equal(t, Stats{DroppedSuspicious: 1}, got.Stats)
	})

	t.Run("cuts long text on rune boundaries after counting", func(t *testing.T) {
		text := strings.Repeat("é", 2500) + strings.Repeat("a", 700) + strings.Repeat("ü", 1500)

		got := read(t, nil, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.Equal(t, 700, got.Entries[0].Cut)
		assert.Equal(t, strings.Repeat("é", 2500)+"\n[... 700 characters cut ...]\n"+strings.Repeat("ü", 1500), got.Entries[0].Text)
		assert.True(t, utf8.ValidString(got.Entries[0].Text))
	})

	t.Run("redacts a secret straddling the cut point before cutting", func(t *testing.T) {
		text := strings.Repeat("a ", 1240) + "password: " + password + "\n" + strings.Repeat(" b", 3000)

		got := read(t, nil, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.Positive(t, got.Entries[0].Cut)
		assert.NotContains(t, got.Entries[0].Text, password[:8])
	})

	t.Run("removes a known value straddling the cut point", func(t *testing.T) {
		known := "orchid-" + "lantern-meadow"
		text := strings.Repeat("a ", 1246) + known + strings.Repeat(" b", 3000)

		got := read(t, []string{known}, userLine(t, "u1", text))

		require.Len(t, got.Entries, 1)
		assert.NotContains(t, got.Entries[0].Text, "orchid")
	})
}

func outputDrop(t *testing.T, name string, input map[string]any) []Drop {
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
	assert.Equal(t, KindToolOutput, dropped[0].Kind)
}

func TestReadSecretSources(t *testing.T) {
	t.Run("secret file read by any program", func(t *testing.T) {
		assertReason(t, "python3 load.py --config=.env", reasonSecretFile)
	})

	t.Run("secret file after a revision colon", func(t *testing.T) {
		assertReason(t, "git show HEAD:.env", reasonSecretFile)
	})

	t.Run("env glob", func(t *testing.T) {
		assertReason(t, "cp deploy/.env* /tmp/x", reasonSecretFile)
	})

	t.Run("envrc", func(t *testing.T) {
		assertReason(t, "source .envrc", reasonSecretFile)
	})

	t.Run("aws directory", func(t *testing.T) {
		assertReason(t, "cp ~/.aws/config /tmp/x", reasonSecretFile)
	})

	t.Run("kube config", func(t *testing.T) {
		assertReason(t, "nl ~/.kube/config", reasonSecretFile)
	})

	t.Run("docker config", func(t *testing.T) {
		assertReason(t, "jq . ~/.docker/config.json", reasonSecretFile)
	})

	t.Run("git credentials", func(t *testing.T) {
		assertReason(t, "xxd ~/.git-credentials", reasonSecretFile)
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
		assert.Equal(t, KindToolCall, got.Dropped[0].Kind)
		assert.Equal(t, "**/*.env", got.Dropped[0].Call)
	})

	t.Run("vault program after a path", func(t *testing.T) {
		assertReason(t, "cd x && /usr/bin/vault list kv", reasonSecretStore)
	})

	t.Run("sops in a substitution", func(t *testing.T) {
		assertReason(t, "echo $(sops values.yaml)", reasonSecretStore)
	})

	t.Run("vault directory is not the store", func(t *testing.T) {
		assertPlainOutput(t, "ls vault/ && grep vault README.md")
	})

	t.Run("op read", func(t *testing.T) {
		assertReason(t, "op read op://a/b", reasonSecretStore)
	})

	t.Run("pass show", func(t *testing.T) {
		assertReason(t, "pass show alpha", reasonSecretStore)
	})

	t.Run("kubectl alias with template", func(t *testing.T) {
		assertReason(t, "k get secrets --template='{{.data}}'", reasonSecretStore)
	})

	t.Run("kubectl describe is kept", func(t *testing.T) {
		assertPlainOutput(t, "kubectl describe secret db")
	})

	t.Run("raw kube config view", func(t *testing.T) {
		assertReason(t, "kubectl config view --raw", reasonSecretStore)
	})

	t.Run("plain kube config view is kept", func(t *testing.T) {
		assertPlainOutput(t, "kubectl config view")
	})

	t.Run("tofu output", func(t *testing.T) {
		assertReason(t, "tofu output -json", reasonSecretStore)
	})

	t.Run("gcloud token", func(t *testing.T) {
		assertReason(t, "gcloud auth print-access-token", reasonSecretStore)
	})

	t.Run("podman inspect", func(t *testing.T) {
		assertReason(t, "podman inspect app", reasonSecretStore)
	})

	t.Run("env without a command", func(t *testing.T) {
		assertReason(t, "env -u HOME", reasonEnvironment)
	})

	t.Run("env over ssh", func(t *testing.T) {
		assertReason(t, "ssh host 'env'", reasonEnvironment)
	})

	t.Run("bare set", func(t *testing.T) {
		assertReason(t, "set | grep A", reasonEnvironment)
	})

	t.Run("export listing", func(t *testing.T) {
		assertReason(t, "export -p", reasonEnvironment)
	})

	t.Run("declare listing", func(t *testing.T) {
		assertReason(t, "declare -x", reasonEnvironment)
	})

	t.Run("process environ", func(t *testing.T) {
		assertReason(t, "tr '\\0' '\\n' < /proc/1/environ", reasonEnvironment)
	})

	t.Run("service manager environment", func(t *testing.T) {
		assertReason(t, "systemctl --user show-environment", reasonEnvironment)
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

func TestReadInjectedText(t *testing.T) {
	t.Run("removes system reminders from tool output", func(t *testing.T) {
		got := read(t, nil,
			useLine(t, "1", "Bash", map[string]any{"command": "ls"}),
			resultLine(t, "1", "kept<system-reminder>noise</system-reminder>"),
		)

		assert.Equal(t, []string{"ls", "kept"}, texts(got))
	})

	t.Run("skips output that is only a reminder", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "1", "<system-reminder>noise</system-reminder>\n"))

		assert.Empty(t, got.Entries)
		assert.Empty(t, got.Dropped)
	})

	t.Run("skips compact summaries", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "user", "isCompactSummary": true, "timestamp": stamp, "message": map[string]any{"content": "summary"}})

		assert.Empty(t, read(t, nil, line).Entries)
	})

	t.Run("keeps a slash command with arguments", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "<command-message>review</command-message>\n<command-name>/review</command-name>\n<command-args>alpha-project</command-args>"))

		assert.Equal(t, []string{"/review alpha-project"}, texts(got))
	})

	t.Run("skips a slash command without arguments", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "<command-name>/clear</command-name>\n<command-args></command-args>"))

		assert.Empty(t, got.Entries)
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
		assert.Equal(t, []Drop{
			{Time: at, Kind: KindToolCall, Tool: "Write", Reason: reasonSecretFile, Call: "/x/.env"},
			{Time: at, Kind: KindToolOutput, Tool: "Write", Reason: reasonSecretFile, Call: "/x/.env"},
		}, got.Dropped)
	})

	t.Run("records an unknown call", func(t *testing.T) {
		got := read(t, nil, resultLine(t, "missing", "output"))

		require.Len(t, got.Dropped, 1)
		assert.Equal(t, reasonUnknownCall, got.Dropped[0].Reason)
		assert.Empty(t, got.Dropped[0].Call)
	})

	t.Run("cuts and cleans the call", func(t *testing.T) {
		known := "orchid-" + "lantern"
		command := "printenv " + known + strings.Repeat(" é", 200)

		got := read(t, []string{known}, useLine(t, "1", "Bash", map[string]any{"command": command}), resultLine(t, "1", "x"))

		require.Len(t, got.Dropped, 1)
		assert.Equal(t, maxCallRunes, utf8.RuneCountInString(got.Dropped[0].Call))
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
		extractor, err := New([]string{"orchid-" + "lantern", " alice ", ""})
		require.NoError(t, err)

		assert.Equal(t, 1, extractor.KnownSecrets())
	})
}

func TestReadSkipped(t *testing.T) {
	t.Run("counts an oversize line", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", strings.Repeat("x", jsonl.MaxLineBytes)))

		assert.Equal(t, Stats{SkippedOversize: 1}, got.Stats)
	})

	t.Run("counts an unreadable header", func(t *testing.T) {
		got := read(t, nil, "{not json")

		assert.Equal(t, Stats{SkippedUnreadable: 1}, got.Stats)
	})

	t.Run("counts an unreadable timestamp", func(t *testing.T) {
		got := read(t, nil, `{"type":"user","message":{"content":"no time"}}`)

		assert.Equal(t, Stats{SkippedUnreadable: 1}, got.Stats)
	})

	t.Run("counts unreadable message content", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", 7))

		assert.Equal(t, Stats{SkippedUnreadable: 1}, got.Stats)
	})

	t.Run("counts an unreadable message", func(t *testing.T) {
		got := read(t, nil, `{"type":"assistant","timestamp":"`+stamp+`","message":7}`)

		assert.Equal(t, Stats{SkippedUnreadable: 1}, got.Stats)
	})

	t.Run("counts an unreadable queued prompt", func(t *testing.T) {
		line := encode(t, map[string]any{"type": "attachment", "timestamp": stamp, "attachment": map[string]any{"type": "queued_command", "prompt": 7, "origin": map[string]any{"kind": "human"}}})

		assert.Equal(t, Stats{SkippedUnreadable: 1}, read(t, nil, line).Stats)
	})

	t.Run("does not count an ignored record type", func(t *testing.T) {
		got := read(t, nil, `{"type":"summary"}`)

		assert.Equal(t, Stats{}, got.Stats)
	})
}

func TestReadHeadless(t *testing.T) {
	line := func(t *testing.T, uuid, entrypoint, text string) string {
		t.Helper()
		return encode(t, map[string]any{"type": "user", "uuid": uuid, "timestamp": stamp, "entrypoint": entrypoint, "message": map[string]any{"content": text}})
	}

	t.Run("skips and counts headless records", func(t *testing.T) {
		got := read(t, nil, line(t, "u1", "sdk-cli", "first"), line(t, "u2", "sdk-cli", "second"))

		assert.Empty(t, got.Entries)
		assert.Equal(t, Stats{SkippedHeadless: 2}, got.Stats)
	})

	t.Run("keeps the interactive records of a mixed log", func(t *testing.T) {
		got := read(t, nil, line(t, "u1", "sdk-cli", "headless"), line(t, "u2", "cli", "typed"))

		assert.Equal(t, []string{"typed"}, texts(got))
		assert.Equal(t, Stats{Entries: 1, SkippedHeadless: 1}, got.Stats)
	})

	t.Run("keeps a record without an entrypoint", func(t *testing.T) {
		got := read(t, nil, userLine(t, "u1", "plain"))

		assert.Equal(t, []string{"plain"}, texts(got))
		assert.Zero(t, got.Stats.SkippedHeadless)
	})
}
