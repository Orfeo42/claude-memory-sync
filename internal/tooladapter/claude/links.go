package claude

import (
	"regexp"

	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
)

const (
	linkOpen    = "[["
	linkClose   = "]]"
	targetGroup = 1
)

var anyWikiLink = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)

func linksToKnowledge(content string) string {
	return anyWikiLink.ReplaceAllStringFunc(content, func(link string) string {
		note, ok := machinelayout.NoteFile(anyWikiLink.FindStringSubmatch(link)[targetGroup])
		if !ok {
			return link
		}
		return linkOpen + layout.Note(note.Project, note.File) + linkClose
	})
}

func linksFromKnowledge(content string) string {
	return anyWikiLink.ReplaceAllStringFunc(content, func(link string) string {
		place := layout.Classify(anyWikiLink.FindStringSubmatch(link)[targetGroup])
		if place.Kind != layout.KindNote {
			return link
		}
		return linkOpen + machinelayout.Note(place.Project, place.File) + linkClose
	})
}
