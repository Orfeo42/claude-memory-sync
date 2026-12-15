package synclist_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/synclist"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		name  string
		rules synclist.Rules
		path  string
		want  bool
	}{
		{"dir prefix exact", synclist.Rules{Include: []string{"skills/keycloak"}}, "skills/keycloak", true},
		{"dir prefix file", synclist.Rules{Include: []string{"skills/keycloak"}}, "skills/keycloak/SKILL.md", true},
		{"dir prefix deep", synclist.Rules{Include: []string{"skills/keycloak"}}, "skills/keycloak/a/b.txt", true},
		{"sibling with shared prefix", synclist.Rules{Include: []string{"skills/keycloak"}}, "skills/keycloak-old/x", false},
		{"glob file", synclist.Rules{Include: []string{"rules/*.md"}}, "rules/go.md", true},
		{"glob file wrong ext", synclist.Rules{Include: []string{"rules/*.md"}}, "rules/go.txt", false},
		{"star does not cross slash", synclist.Rules{Include: []string{"rules/*.md"}}, "rules/a/go.md", false},
		{"middle star", synclist.Rules{Include: []string{"projects/*/memory"}}, "projects/abc/memory/note.md", true},
		{"middle star too short", synclist.Rules{Include: []string{"projects/*/memory"}}, "projects/abc", false},
		{"file exact", synclist.Rules{Include: []string{"CLAUDE.md"}}, "CLAUDE.md", true},
		{"file other", synclist.Rules{Include: []string{"CLAUDE.md"}}, "OTHER.md", false},
		{"under dir named like file", synclist.Rules{Include: []string{"CLAUDE.md"}}, "CLAUDE.md/x", true},
		{"exclude wins", synclist.Rules{Include: []string{"skills"}, Exclude: []string{"skills/synced"}}, "skills/synced/a.md", false},
		{"exclude sibling kept", synclist.Rules{Include: []string{"skills"}, Exclude: []string{"skills/synced"}}, "skills/mine/a.md", true},
		{"empty include", synclist.Rules{}, "CLAUDE.md", false},
		{"trailing slash", synclist.Rules{Include: []string{"skills/"}}, "skills/a.md", true},
		{"dot slash", synclist.Rules{Include: []string{"./skills"}}, "skills/a.md", true},
		{"whitespace", synclist.Rules{Include: []string{"  skills  "}}, "skills/a.md", true},
		{"pattern longer than path", synclist.Rules{Include: []string{"skills/a/b"}}, "skills/a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.rules.Match(tt.path))
		})
	}
}

func TestMayContain(t *testing.T) {
	rules := synclist.Rules{
		Include: []string{"CLAUDE.md", "skills", "projects/*/memory"},
		Exclude: []string{"skills/synced"},
	}
	tests := []struct {
		name  string
		rules synclist.Rules
		dir   string
		want  bool
	}{
		{"root empty", rules, "", true},
		{"root dot", rules, ".", true},
		{"root without include", synclist.Rules{}, "", false},
		{"ancestor of include", rules, "projects", true},
		{"ancestor deeper", rules, "projects/abc", true},
		{"inside include", rules, "projects/abc/memory/sub", true},
		{"inside skills", rules, "skills/mine", true},
		{"unrelated", rules, "cache", false},
		{"sibling under ancestor", rules, "projects/abc/other", false},
		{"excluded", rules, "skills/synced", false},
		{"child of excluded", rules, "skills/synced/x", false},
		{"sibling of excluded", rules, "skills/other", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.rules.MayContain(tt.dir))
		})
	}
}

func TestValidate(t *testing.T) {
	t.Run("valid set", func(t *testing.T) {
		rules := synclist.Rules{Include: []string{"CLAUDE.md", "rules/*.md", "projects/*/memory", "a/[ab]?"}, Exclude: []string{"./skills/"}}
		require.NoError(t, rules.Validate())
	})

	invalid := []string{"", "   ", "/", "/abs", "a//b", "a/./b", "./.", "a/../b", "..", "a/[", "[a"}
	for _, pattern := range invalid {
		t.Run("invalid include "+pattern, func(t *testing.T) {
			err := synclist.Rules{Include: []string{pattern}}.Validate()
			require.Error(t, err)
			assert.ErrorIs(t, err, domain.ErrValidation)
		})
	}

	t.Run("invalid exclude", func(t *testing.T) {
		err := synclist.Rules{Include: []string{"a"}, Exclude: []string{"a//b"}}.Validate()
		assert.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestParseClient(t *testing.T) {
	defaults := synclist.DefaultClient()

	t.Run("empty input", func(t *testing.T) {
		got, err := synclist.ParseClient(nil)
		require.NoError(t, err)
		assert.Equal(t, defaults, got)
	})

	t.Run("whitespace and comments", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("  \n# nothing here\n"))
		require.NoError(t, err)
		assert.Equal(t, defaults, got)
	})

	t.Run("partial file", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("send:\n  exclude:\n    - skills/private\n"))
		require.NoError(t, err)
		want := defaults
		want.Send.Exclude = []string{"skills/private"}
		assert.Equal(t, want, got)
	})

	t.Run("empty include stays empty", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("receive:\n  include: []\n"))
		require.NoError(t, err)
		assert.Empty(t, got.Receive.Include)
		assert.NotNil(t, got.Receive.Include)
		assert.Equal(t, defaults.Receive.Exclude, got.Receive.Exclude)
		assert.Equal(t, defaults.Send, got.Send)
	})

	t.Run("conflict remote", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("conflict: remote\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.ConflictRemote, got.Conflict)
	})

	t.Run("unknown key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("bogus: 1\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown nested key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("send:\n  bogus: []\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad conflict", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("conflict: both\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad pattern", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("send:\n  include:\n    - /abs\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad yaml", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("send: [\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestParseServer(t *testing.T) {
	t.Run("empty input", func(t *testing.T) {
		got, err := synclist.ParseServer(nil)
		require.NoError(t, err)
		assert.Equal(t, synclist.DefaultServer(), got)
	})

	t.Run("partial", func(t *testing.T) {
		got, err := synclist.ParseServer([]byte("exclude: []\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.DefaultServer().Include, got.Include)
		assert.Empty(t, got.Exclude)
	})

	t.Run("unknown key", func(t *testing.T) {
		_, err := synclist.ParseServer([]byte("send: {}\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad pattern", func(t *testing.T) {
		_, err := synclist.ParseServer([]byte("include:\n  - a/../b\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestRoundTrip(t *testing.T) {
	t.Run("client defaults", func(t *testing.T) {
		client := synclist.DefaultClient()
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("client empty lists", func(t *testing.T) {
		client := synclist.Client{
			Conflict: synclist.ConflictRemote,
			Send:     synclist.Rules{Include: []string{}, Exclude: []string{}},
			Receive:  synclist.Rules{Include: []string{"a"}, Exclude: []string{}},
		}
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("server defaults", func(t *testing.T) {
		data, err := synclist.MarshalServer(synclist.DefaultServer())
		require.NoError(t, err)
		got, err := synclist.ParseServer(data)
		require.NoError(t, err)
		assert.Equal(t, synclist.DefaultServer(), got)
	})

	t.Run("server empty lists", func(t *testing.T) {
		rules := synclist.Rules{Include: []string{}, Exclude: []string{}}
		data, err := synclist.MarshalServer(rules)
		require.NoError(t, err)
		got, err := synclist.ParseServer(data)
		require.NoError(t, err)
		assert.Equal(t, rules, got)
	})
}

func TestDefaults(t *testing.T) {
	t.Run("client values", func(t *testing.T) {
		got := synclist.DefaultClient()
		assert.Equal(t, synclist.ConflictLocal, got.Conflict)
		assert.Equal(t, []string{"CLAUDE.md", "rules/*.md", "skills", "agents", "projects/*/memory"}, got.Send.Include)
		assert.Equal(t, []string{"skills/synced", "skills/.trash"}, got.Receive.Exclude)
	})

	t.Run("server values", func(t *testing.T) {
		got := synclist.DefaultServer()
		assert.Equal(t, []string{"global/CLAUDE.md", "global/rules/*.md", "global/skills", "global/agents", "projects/*/memory"}, got.Include)
		assert.Equal(t, []string{"global/skills/synced", "global/skills/.trash"}, got.Exclude)
	})

	t.Run("independent slices", func(t *testing.T) {
		first := synclist.DefaultClient()
		first.Send.Include[0] = "changed"
		first.Receive.Exclude = append(first.Receive.Exclude, "x")
		second := synclist.DefaultClient()
		assert.Equal(t, "CLAUDE.md", second.Send.Include[0])
		assert.Len(t, second.Receive.Exclude, 2)
		assert.Equal(t, "CLAUDE.md", second.Receive.Include[0])

		server := synclist.DefaultServer()
		server.Include[0] = "changed"
		assert.Equal(t, "global/CLAUDE.md", synclist.DefaultServer().Include[0])
	})
}

func TestLines(t *testing.T) {
	t.Run("parse", func(t *testing.T) {
		got := synclist.ParseLines("  a/b \n\n# comment\r\nc\n")
		assert.Equal(t, []string{"a/b", "c"}, got)
	})

	t.Run("parse empty", func(t *testing.T) {
		got := synclist.ParseLines("")
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("join", func(t *testing.T) {
		assert.Equal(t, "a\nb", synclist.JoinLines([]string{"a", "b"}))
		assert.Empty(t, synclist.JoinLines(nil))
	})
}
