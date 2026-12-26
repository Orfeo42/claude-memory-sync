package synclist_test

import (
	"encoding/json"
	"strings"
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

	t.Run("conflict only keeps default roots", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("conflict: remote\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.ConflictRemote, got.Conflict)
		assert.Equal(t, defaults.Roots, got.Roots)
	})

	t.Run("bad conflict", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("conflict: both\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("empty roots map", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots: {}\n"))
		require.NoError(t, err)
		assert.NotNil(t, got.Roots)
		assert.Empty(t, got.Roots)
		assert.Equal(t, synclist.ConflictLocal, got.Conflict)
	})

	t.Run("roots replace defaults", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n"))
		require.NoError(t, err)
		assert.Equal(t, []string{"notes"}, got.RootNames())
	})

	t.Run("only send include leaves every other list empty", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    send:\n      include:\n        - docs\n"))
		require.NoError(t, err)
		root := got.Roots["notes"]
		assert.Equal(t, []string{"docs"}, root.Send.Include)
		assert.NotNil(t, root.Send.Exclude)
		assert.Empty(t, root.Send.Exclude)
		assert.NotNil(t, root.Receive.Include)
		assert.Empty(t, root.Receive.Include)
		assert.NotNil(t, root.Receive.Exclude)
		assert.Empty(t, root.Receive.Exclude)
	})

	t.Run("path kept verbatim", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool/\n"))
		require.NoError(t, err)
		assert.Equal(t, "~/.other-tool/", got.Roots["notes"].Path)
	})

	t.Run("kind defaults to plain", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.KindPlain, got.Roots["notes"].Kind)
	})

	t.Run("kind claude", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  main:\n    path: ~/.claude\n    kind: claude\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.KindClaude, got.Roots["main"].Kind)
	})

	t.Run("unknown kind", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    kind: other\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("missing path", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    kind: plain\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("blank path", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: \"  \"\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("two claude roots", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  a:\n    path: ~/.claude\n    kind: claude\n  b:\n    path: ~/.other-tool\n    kind: claude\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("root name uppercase", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  Notes:\n    path: ~/.other-tool\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("root name leading dash", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  -notes:\n    path: ~/.other-tool\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("root name with slash", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  a/b:\n    path: ~/.other-tool\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("root name too long", func(t *testing.T) {
		name := strings.Repeat("a", 33)
		_, err := synclist.ParseClient([]byte("roots:\n  " + name + ":\n    path: ~/.other-tool\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("root name max length and dash", func(t *testing.T) {
		name := "a-" + strings.Repeat("b", 30)
		got, err := synclist.ParseClient([]byte("roots:\n  " + name + ":\n    path: ~/.other-tool\n"))
		require.NoError(t, err)
		assert.Equal(t, []string{name}, got.RootNames())
	})

	t.Run("unknown top-level key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("bogus: 1\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("old top-level send is unknown", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("send:\n  include: []\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown root key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    bogus: 1\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("unknown rules key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    send:\n      bogus: []\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad send pattern", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    send:\n      include:\n        - /abs\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad receive pattern", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    receive:\n      exclude:\n        - a//b\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("sessions under the claude root", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      include: [HOME-alpha-project]\n      exclude: [HOME-beta]\n"))
		require.NoError(t, err)
		assert.Equal(t, synclist.Rules{Include: []string{"HOME-alpha-project"}, Exclude: []string{"HOME-beta"}}, got.Roots["claude"].Sessions)
	})

	t.Run("no session is selected without the section", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n"))
		require.NoError(t, err)
		assert.Empty(t, got.Roots["claude"].Sessions.Include)
		assert.False(t, got.Roots["claude"].Sessions.Match("HOME"))
	})

	t.Run("exclude wins over a session include", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      include: [\"*\"]\n      exclude: [HOME-beta]\n"))
		require.NoError(t, err)
		assert.True(t, got.Roots["claude"].Sessions.Match("HOME-alpha-project"))
		assert.False(t, got.Roots["claude"].Sessions.Match("HOME-beta"))
	})

	t.Run("unknown sessions key", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      projects: []\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("session pattern with a slash", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      include: [a/b]\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("session exclude pattern with a trailing slash", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      exclude: [HOME/]\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("bad session pattern", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n    sessions:\n      include: [\"HOME-[\"]\n"))
		assert.ErrorIs(t, err, domain.ErrValidation)
	})

	t.Run("sessions on a plain root", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots:\n  notes:\n    path: ~/.other-tool\n    sessions:\n      include: [\"*\"]\n"))
		require.ErrorIs(t, err, domain.ErrValidation)
		assert.ErrorContains(t, err, "sessions need a root of a tool")
	})

	t.Run("old extracts key", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("conflict: remote\nextracts:\n  projects:\n    - HOME-alpha-project\n"))
		require.NoError(t, err)
		assert.True(t, got.OldExtracts)
		assert.Equal(t, synclist.ConflictRemote, got.Conflict)
		assert.Equal(t, synclist.DefaultClient().Roots, got.Roots)
	})

	t.Run("old extracts key without a value", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("extracts:\n"))
		require.NoError(t, err)
		assert.True(t, got.OldExtracts)
	})

	t.Run("old extracts key with any content next to roots", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("extracts: [1, {bogus: x}]\nroots:\n  notes:\n    path: ~/.other-tool\n"))
		require.NoError(t, err)
		assert.True(t, got.OldExtracts)
		assert.Equal(t, []string{"notes"}, got.RootNames())
	})

	t.Run("no old extracts key", func(t *testing.T) {
		got, err := synclist.ParseClient([]byte("conflict: local\n"))
		require.NoError(t, err)
		assert.False(t, got.OldExtracts)
	})

	t.Run("bad yaml", func(t *testing.T) {
		_, err := synclist.ParseClient([]byte("roots: [\n"))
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

	t.Run("client two roots", func(t *testing.T) {
		client := synclist.Client{
			Conflict: synclist.ConflictRemote,
			Roots: map[string]synclist.Root{
				"claude": {
					Path:    "~/.claude",
					Kind:    synclist.KindClaude,
					Send:    synclist.Rules{Include: []string{"CLAUDE.md"}, Exclude: []string{"skills/.trash"}},
					Receive: synclist.Rules{Include: []string{"rules/*.md"}, Exclude: []string{}},
				},
				"notes": {
					Path:    "~/.other-tool",
					Kind:    synclist.KindPlain,
					Send:    synclist.Rules{Include: []string{"docs"}, Exclude: []string{}},
					Receive: synclist.Rules{Include: []string{"docs"}, Exclude: []string{"docs/tmp"}},
				},
			},
		}
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("client empty lists", func(t *testing.T) {
		client := synclist.Client{
			Conflict: synclist.ConflictLocal,
			Roots: map[string]synclist.Root{
				"notes": {
					Path:    "~/.other-tool",
					Kind:    synclist.KindPlain,
					Send:    synclist.Rules{Include: []string{}, Exclude: []string{}},
					Receive: synclist.Rules{Include: []string{}, Exclude: []string{}},
				},
			},
		}
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("client sessions", func(t *testing.T) {
		client := synclist.DefaultClient()
		root := client.Roots["claude"]
		root.Sessions = synclist.Rules{Include: []string{"*"}, Exclude: []string{}}
		client.Roots["claude"] = root
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("client without session patterns writes no section", func(t *testing.T) {
		client := synclist.DefaultClient()
		root := client.Roots["claude"]
		root.Sessions = synclist.Rules{Include: []string{}, Exclude: []string{}}
		client.Roots["claude"] = root
		data, err := client.Marshal()
		require.NoError(t, err)
		assert.NotContains(t, string(data), "sessions")
	})

	t.Run("client never writes the old extracts key", func(t *testing.T) {
		client := synclist.DefaultClient()
		client.OldExtracts = true
		data, err := client.Marshal()
		require.NoError(t, err)
		assert.NotContains(t, strings.ToLower(string(data)), "extracts")
		encoded, err := json.Marshal(client)
		require.NoError(t, err)
		assert.NotContains(t, strings.ToLower(string(encoded)), "extracts")
	})

	t.Run("client no roots", func(t *testing.T) {
		client := synclist.Client{Conflict: synclist.ConflictLocal, Roots: map[string]synclist.Root{}}
		data, err := client.Marshal()
		require.NoError(t, err)
		got, err := synclist.ParseClient(data)
		require.NoError(t, err)
		assert.Equal(t, client, got)
	})

	t.Run("client marshal writes every key", func(t *testing.T) {
		client := synclist.Client{
			Conflict: synclist.ConflictLocal,
			Roots:    map[string]synclist.Root{"notes": {Path: "~/.other-tool", Kind: synclist.KindPlain}},
		}
		data, err := client.Marshal()
		require.NoError(t, err)
		text := string(data)
		assert.Contains(t, text, "send:")
		assert.Contains(t, text, "receive:")
		assert.Contains(t, text, "include: []")
		assert.Contains(t, text, "exclude: []")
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
		assert.Equal(t, []string{synclist.DefaultRootName}, got.RootNames())
		root := got.Roots[synclist.DefaultRootName]
		assert.Equal(t, "~/.claude", root.Path)
		assert.Equal(t, synclist.KindClaude, root.Kind)
		assert.Equal(t, []string{"CLAUDE.md", "rules/*.md", "skills", "agents", "projects/*/memory"}, root.Send.Include)
		assert.Equal(t, []string{"skills/synced", "skills/.trash"}, root.Send.Exclude)
		assert.Equal(t, root.Send, root.Receive)
	})

	t.Run("server values", func(t *testing.T) {
		got := synclist.DefaultServer()
		assert.Equal(t, []string{"global/CLAUDE.md", "global/rules/*.md", "global/skills", "global/agents", "projects/*/memory"}, got.Include)
		assert.Equal(t, []string{"global/skills/synced", "global/skills/.trash"}, got.Exclude)
	})

	t.Run("independent slices", func(t *testing.T) {
		first := synclist.DefaultClient()
		root := first.Roots[synclist.DefaultRootName]
		root.Send.Include[0] = "changed"
		root.Receive.Exclude = append(root.Receive.Exclude, "x")
		first.Roots["extra"] = synclist.Root{Path: "~/.other-tool"}
		second := synclist.DefaultClient()
		secondRoot := second.Roots[synclist.DefaultRootName]
		assert.Equal(t, "CLAUDE.md", secondRoot.Send.Include[0])
		assert.Len(t, secondRoot.Receive.Exclude, 2)
		assert.Equal(t, "CLAUDE.md", secondRoot.Receive.Include[0])
		assert.Len(t, second.Roots, 1)
		secondRoot.Send.Include[1] = "changed"
		assert.Equal(t, "rules/*.md", synclist.DefaultClient().Roots[synclist.DefaultRootName].Receive.Include[1])
		secondRoot.Receive.Include[2] = "changed"
		assert.Equal(t, "skills", synclist.DefaultClient().Roots[synclist.DefaultRootName].Send.Include[2])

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

func TestRootNames(t *testing.T) {
	t.Run("sorted", func(t *testing.T) {
		client := synclist.Client{Roots: map[string]synclist.Root{"zeta": {}, "alpha": {}, "mid": {}}}
		assert.Equal(t, []string{"alpha", "mid", "zeta"}, client.RootNames())
	})

	t.Run("none", func(t *testing.T) {
		assert.Empty(t, synclist.Client{}.RootNames())
	})
}

func TestNamespace(t *testing.T) {
	t.Run("claude global file", func(t *testing.T) {
		assert.Equal(t, "global/CLAUDE.md", synclist.Namespace("claude", synclist.KindClaude, "CLAUDE.md"))
	})

	t.Run("claude nested file", func(t *testing.T) {
		assert.Equal(t, "global/skills/a/SKILL.md", synclist.Namespace("claude", synclist.KindClaude, "skills/a/SKILL.md"))
	})

	t.Run("claude projects unchanged", func(t *testing.T) {
		assert.Equal(t, "projects/abc/memory/n.md", synclist.Namespace("claude", synclist.KindClaude, "projects/abc/memory/n.md"))
	})

	t.Run("claude name is ignored", func(t *testing.T) {
		assert.Equal(t, "global/CLAUDE.md", synclist.Namespace("main", synclist.KindClaude, "CLAUDE.md"))
	})

	t.Run("plain", func(t *testing.T) {
		assert.Equal(t, "roots/notes/docs/a.md", synclist.Namespace("notes", synclist.KindPlain, "docs/a.md"))
	})

	t.Run("plain projects prefix is not special", func(t *testing.T) {
		assert.Equal(t, "roots/notes/projects/a.md", synclist.Namespace("notes", synclist.KindPlain, "projects/a.md"))
	})
}

func locateClient() synclist.Client {
	return synclist.Client{
		Conflict: synclist.ConflictLocal,
		Roots: map[string]synclist.Root{
			"main": {
				Path:    "~/.claude",
				Kind:    synclist.KindClaude,
				Send:    synclist.Rules{Include: []string{"CLAUDE.md", "projects/*/memory"}, Exclude: []string{}},
				Receive: synclist.Rules{Include: []string{}, Exclude: []string{}},
			},
			"notes": {
				Path:    "~/.other-tool",
				Kind:    synclist.KindPlain,
				Send:    synclist.Rules{Include: []string{"docs"}, Exclude: []string{"docs/private"}},
				Receive: synclist.Rules{Include: []string{}, Exclude: []string{}},
			},
		},
	}
}

func TestLocate(t *testing.T) {
	client := locateClient()

	t.Run("global", func(t *testing.T) {
		got, ok := client.Locate("global/skills/a/SKILL.md")
		require.True(t, ok)
		assert.Equal(t, synclist.Location{Root: "main", Path: "skills/a/SKILL.md"}, got)
	})

	t.Run("projects", func(t *testing.T) {
		got, ok := client.Locate("projects/abc/memory/n.md")
		require.True(t, ok)
		assert.Equal(t, synclist.Location{Root: "main", Path: "projects/abc/memory/n.md"}, got)
	})

	t.Run("plain root", func(t *testing.T) {
		got, ok := client.Locate("roots/notes/docs/a.md")
		require.True(t, ok)
		assert.Equal(t, synclist.Location{Root: "notes", Path: "docs/a.md"}, got)
	})

	t.Run("unknown root", func(t *testing.T) {
		_, ok := client.Locate("roots/other/docs/a.md")
		assert.False(t, ok)
	})

	t.Run("claude root under roots prefix", func(t *testing.T) {
		_, ok := client.Locate("roots/main/x")
		assert.False(t, ok)
	})

	t.Run("roots without remainder", func(t *testing.T) {
		_, ok := client.Locate("roots/notes")
		assert.False(t, ok)
	})

	t.Run("roots with empty remainder", func(t *testing.T) {
		_, ok := client.Locate("roots/notes/")
		assert.False(t, ok)
	})

	t.Run("global without remainder", func(t *testing.T) {
		_, ok := client.Locate("global/")
		assert.False(t, ok)
	})

	t.Run("projects without remainder", func(t *testing.T) {
		_, ok := client.Locate("projects/")
		assert.False(t, ok)
	})

	t.Run("no claude root", func(t *testing.T) {
		plainOnly := synclist.Client{Roots: map[string]synclist.Root{"notes": client.Roots["notes"]}}
		_, ok := plainOnly.Locate("global/CLAUDE.md")
		assert.False(t, ok)
		_, ok = plainOnly.Locate("projects/abc/memory/n.md")
		assert.False(t, ok)
		got, ok := plainOnly.Locate("roots/notes/docs/a.md")
		require.True(t, ok)
		assert.Equal(t, "notes", got.Root)
	})

	t.Run("root level file", func(t *testing.T) {
		_, ok := client.Locate("README.md")
		assert.False(t, ok)
	})

	t.Run("topics", func(t *testing.T) {
		_, ok := client.Locate("topics/x")
		assert.False(t, ok)
	})

	t.Run("archive", func(t *testing.T) {
		_, ok := client.Locate("archive/x")
		assert.False(t, ok)
	})

	t.Run("empty", func(t *testing.T) {
		_, ok := client.Locate("")
		assert.False(t, ok)
	})

	t.Run("round trip with namespace", func(t *testing.T) {
		got, ok := client.Locate(synclist.Namespace("notes", synclist.KindPlain, "docs/a.md"))
		require.True(t, ok)
		assert.Equal(t, synclist.Location{Root: "notes", Path: "docs/a.md"}, got)
		got, ok = client.Locate(synclist.Namespace("main", synclist.KindClaude, "CLAUDE.md"))
		require.True(t, ok)
		assert.Equal(t, synclist.Location{Root: "main", Path: "CLAUDE.md"}, got)
	})
}

func TestSends(t *testing.T) {
	client := locateClient()

	t.Run("claude file in send list", func(t *testing.T) {
		assert.True(t, client.Sends("global/CLAUDE.md"))
	})

	t.Run("claude file not in send list", func(t *testing.T) {
		assert.False(t, client.Sends("global/agents/a.md"))
	})

	t.Run("project memory", func(t *testing.T) {
		assert.True(t, client.Sends("projects/abc/memory/n.md"))
	})

	t.Run("project outside memory", func(t *testing.T) {
		assert.False(t, client.Sends("projects/abc/other/n.md"))
	})

	t.Run("plain file in send list", func(t *testing.T) {
		assert.True(t, client.Sends("roots/notes/docs/a.md"))
	})

	t.Run("plain file excluded", func(t *testing.T) {
		assert.False(t, client.Sends("roots/notes/docs/private/a.md"))
	})

	t.Run("unlocatable", func(t *testing.T) {
		assert.False(t, client.Sends("topics/x"))
	})

	t.Run("unknown root", func(t *testing.T) {
		assert.False(t, client.Sends("roots/other/docs/a.md"))
	})
}

func TestWithoutSessions(t *testing.T) {
	client := func() synclist.Client {
		return synclist.Client{
			Conflict: synclist.ConflictLocal,
			Roots: map[string]synclist.Root{
				"claude": {Path: "~/.claude", Kind: synclist.KindClaude, Sessions: synclist.Rules{Include: []string{"HOME-alpha-project"}}},
			},
		}
	}

	t.Run("the marshalled copy holds no sessions", func(t *testing.T) {
		data, err := client().WithoutSessions().Marshal()
		require.NoError(t, err)
		assert.NotContains(t, string(data), "sessions")
		assert.NotContains(t, string(data), "HOME-alpha-project")
		assert.Contains(t, string(data), "~/.claude")
	})

	t.Run("leaves the original untouched", func(t *testing.T) {
		original := client()

		original.WithoutSessions()

		assert.Equal(t, client(), original)
	})
}
