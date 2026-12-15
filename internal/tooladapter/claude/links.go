package claude

import (
	"path"
	"regexp"

	"claude-memory-sync/internal/layout"
)

const (
	linkOpen      = "[["
	linkClose     = "]]"
	noteFileGroup = 2
)

var (
	toolNoteLink = regexp.MustCompile(`\[\[projects/([^/\]\n]+)/memory/([^/\]\n]+\.md)\]\]`)
	anyWikiLink  = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
)

func linksToKnowledge(content string) string {
	return toolNoteLink.ReplaceAllStringFunc(content, func(link string) string {
		parts := toolNoteLink.FindStringSubmatch(link)
		if parts[noteFileGroup] == notesIndexName {
			return link
		}
		return linkOpen + layout.Note(parts[1], parts[noteFileGroup]) + linkClose
	})
}

func linksFromKnowledge(content string) string {
	return anyWikiLink.ReplaceAllStringFunc(content, func(link string) string {
		target := anyWikiLink.FindStringSubmatch(link)[1]
		place := layout.Classify(target)
		if place.Kind != layout.KindNote {
			return link
		}
		return linkOpen + path.Join(projectsDirName, place.Project, notesDirName, place.File) + linkClose
	})
}
