package topics_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/topics"
)

var factsSection = "## Facts\n\n- A fact. (sources: [[" + appEntry + "]])\n- Another. (sources: [[" + libEntry + "]])\n"

func TestWithoutFacts(t *testing.T) {
	t.Run("removes a section in the middle", func(t *testing.T) {
		page := strings.Replace(pageDoc, "## Sub-topics", factsSection+"\n## Sub-topics", 1)

		assert.Equal(t, pageDoc, string(topics.WithoutFacts([]byte(page))))
	})

	t.Run("removes a section at the end", func(t *testing.T) {
		page := pageDoc + "\n" + factsSection

		assert.Equal(t, pageDoc, string(topics.WithoutFacts([]byte(page))))
	})

	t.Run("returns a page without the section unchanged", func(t *testing.T) {
		page := pageDoc + "\n\n## Facts and more\n\ntext\n\n"

		assert.Equal(t, page, string(topics.WithoutFacts([]byte(page))))
	})

	t.Run("equals the rendered page of a topic without facts", func(t *testing.T) {
		bare := topics.Topic{Slug: "go", Description: "Go"}
		rendered := bare.Render(topics.View{})

		got := topics.WithoutFacts([]byte(string(rendered) + "\n" + factsSection))

		assert.Equal(t, string(rendered), string(got))
	})
}
