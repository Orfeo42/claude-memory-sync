package flowcheck

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

const validSet = `
notes:
  - {project: HOME-made-up, file: port.md, content: "The queue  listens on\nPort 7001."}
rules:
  - {file: made-up.md, content: "Always log the request id."}
skills:
  - {name: made-up-check, content: "Run the made-up check."}
sessions:
  - project: HOME-made-up
    entries:
      - {at: 2026-12-01T10:00:00Z, kind: user, text: "The retention is nine days."}
      - {at: 2026-12-01T10:01:00Z, kind: tool_output, text: "ignored output"}
cases:
  - name: one
    category: facts
    kept: ["port 7001", "nine days"]
    once: ["request id"]
    gone: ["made-up check"]
    unchanged: ["HOME-made-up/port.md"]
`

func assertInvalid(t *testing.T, data, message string, attrs ...string) {
	t.Helper()
	_, err := Parse([]byte(data))
	require.ErrorIs(t, err, domain.ErrValidation)
	assert.Contains(t, err.Error(), message)
	all := domain.ErrorAttrs(err)
	got := make([]string, 0, len(all))
	for _, attr := range all {
		got = append(got, attr.Key+"="+attr.Value.String())
	}
	assert.Subset(t, got, attrs)
}

func TestParse(t *testing.T) {
	t.Run("valid set", func(t *testing.T) {
		set, err := Parse([]byte(validSet))

		require.NoError(t, err)
		assert.Len(t, set.Sessions[0].Entries, 2)
		assert.Equal(t, 2026, set.Sessions[0].Entries[0].At.Year())
		assert.Len(t, set.seeded(), 3)
	})

	t.Run("unknown key", func(t *testing.T) {
		assertInvalid(t, "notez: []\n", "decode set failed")
	})

	t.Run("case without a name", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, kept: [text]}\n  - {category: c, kept: [text]}\n",
			"case without a name", "position=2")
	})

	t.Run("case name used twice", func(t *testing.T) {
		assertInvalid(t, `
rules: [{file: a.md, content: text}]
cases:
  - {name: dup, category: c, kept: [text]}
  - {name: dup, category: c, kept: [text]}
`, "case name used twice", "case=dup")
	})

	t.Run("case without a category", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, kept: [x]}\n", "case without a category", "case=n")
	})

	t.Run("case without an expectation", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c}\n", "case without an expectation", "case=n")
	})

	t.Run("case names no seeded note", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, unchanged: [HOME-made-up/none.md]}\n",
			"case names no seeded note", "case=n", "note=HOME-made-up/none.md")
	})

	t.Run("unknown phrase in kept", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, kept: [typo]}\n", "phrase is in no seeded text", "case=n", "phrase=typo")
	})

	t.Run("unknown phrase in once", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, once: [typo]}\n", "phrase is in no seeded text", "case=n")
	})

	t.Run("at_most_once alone is an expectation", func(t *testing.T) {
		set, err := Parse([]byte("rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, at_most_once: [text]}\n"))

		require.NoError(t, err)
		assert.Equal(t, []string{"text"}, set.Cases[0].AtMostOnce)
	})

	t.Run("unknown phrase in at_most_once", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, at_most_once: [typo]}\n", "phrase is in no seeded text", "case=n")
	})

	t.Run("empty phrase in at_most_once", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, at_most_once: ['']}\n",
			"phrase is in no seeded text", "case=n")
	})

	t.Run("only_in_notes alone is an expectation", func(t *testing.T) {
		set, err := Parse([]byte("rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, only_in_notes: [text]}\n"))

		require.NoError(t, err)
		assert.Equal(t, []string{"text"}, set.Cases[0].OnlyInNotes)
	})

	t.Run("unknown phrase in only_in_notes", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, only_in_notes: [typo]}\n", "phrase is in no seeded text", "case=n", "phrase=typo")
	})

	t.Run("replaced alone is an expectation", func(t *testing.T) {
		set, err := Parse([]byte("notes: [{project: p, file: a.md, content: x}]\ncases:\n  - {name: n, category: c, replaced: [p/a.md]}\n"))

		require.NoError(t, err)
		assert.Equal(t, []string{"p/a.md"}, set.Cases[0].Replaced)
	})

	t.Run("replaced names no seeded note", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, replaced: [HOME-made-up/none.md]}\n",
			"case names no seeded note", "case=n", "note=HOME-made-up/none.md")
	})

	t.Run("empty note in replaced", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, replaced: ['']}\n",
			"case names no seeded note", "case=n")
	})

	t.Run("unknown phrase in gone", func(t *testing.T) {
		assertInvalid(t, "cases:\n  - {name: n, category: c, gone: [typo]}\n", "phrase is in no seeded text", "case=n")
	})

	t.Run("empty phrase", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, gone: [' ']}\n",
			"phrase is in no seeded text", "case=n")
	})

	t.Run("set without cases", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\n", "set without cases")
	})

	t.Run("note file that is not a note", func(t *testing.T) {
		assertInvalid(t, "notes: [{project: p, file: a.txt, content: x}]\n",
			"seeded file is not a note, rule or skill", "path=knowledge/projects/p/notes/a.txt")
	})

	t.Run("rule file that is not a rule", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.txt, content: x}]\n", "seeded file is not a note, rule or skill", "path=knowledge/rules/a.txt")
	})

	t.Run("skill without a name", func(t *testing.T) {
		assertInvalid(t, "skills: [{content: x}]\n", "seeded file is not a note, rule or skill", "path=knowledge/skills/skill.md")
	})

	t.Run("empty phrase in kept", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, kept: ['']}\n",
			"phrase is in no seeded text", "case=n")
	})

	t.Run("empty phrase in once", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, once: ['']}\n",
			"phrase is in no seeded text", "case=n")
	})

	t.Run("empty note in unchanged", func(t *testing.T) {
		assertInvalid(t, "rules: [{file: a.md, content: text}]\ncases:\n  - {name: n, category: c, unchanged: ['']}\n",
			"case names no seeded note", "case=n")
	})

	t.Run("unknown session kind", func(t *testing.T) {
		assertInvalid(t, "sessions:\n  - project: p\n    entries:\n      - {at: 2026-12-01T10:00:00Z, kind: robot, text: x}\n",
			"unknown session entry kind", "kind=robot")
	})

	t.Run("session entries out of order", func(t *testing.T) {
		assertInvalid(t, `
sessions:
  - project: p
    entries:
      - {at: 2026-12-01T10:00:00Z, kind: user, text: x}
      - {at: 2026-12-01T09:00:00Z, kind: user, text: y}
`, "session entries are not in time order", "project=p")
	})

	t.Run("two seeded files on one path", func(t *testing.T) {
		assertInvalid(t, "rules:\n  - {file: a.md, content: x}\n  - {file: a.md, content: y}\n",
			"two seeded files on one path", "path=knowledge/rules/a.md")
	})
}

func TestLoad(t *testing.T) {
	t.Run("embedded main set", func(t *testing.T) {
		set, err := Load(SetMain)

		require.NoError(t, err)
		assert.Equal(t, SetMain, set.Name)
	})

	t.Run("embedded held-back set", func(t *testing.T) {
		set, err := Load(SetHeldBack)

		require.NoError(t, err)
		assert.Equal(t, SetHeldBack, set.Name)
	})

	t.Run("unknown set", func(t *testing.T) {
		_, err := Load("other")

		require.ErrorIs(t, err, domain.ErrValidation)
	})
}
