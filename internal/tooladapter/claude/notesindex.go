package claude

import (
	"cmp"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/topics"
)

const (
	indexIntro    = indexContent + "\nNotes of this project by topic. Read a file in this folder when its subject comes up. This list is generated from the note files and overwritten, so keep knowledge in its own file, not only in a line here.\n\n"
	otherGroup    = "other"
	maxIndexBytes = 16000
	maxIndexLines = 150
)

type indexedNote struct {
	file    string
	updated time.Time
	group   string
}

func (Adapter) DerivedFiles(entries []tooladapter.Entry) []tooladapter.File {
	projects := notesByProject(entries, noteTopics(entries))

	files := make([]tooladapter.File, 0, len(projects))
	for _, project := range slices.Sorted(maps.Keys(projects)) {
		notes := projects[project]
		slices.SortFunc(notes, func(a, b indexedNote) int {
			return cmp.Or(b.updated.Compare(a.updated), strings.Compare(a.file, b.file))
		})
		content := renderIndex(notes, len(notes))
		if len(content) > maxIndexBytes || strings.Count(content, "\n") > maxIndexLines {
			listed := sort.Search(len(notes), func(fewer int) bool {
				shortened := renderIndex(notes, fewer+1)
				return len(shortened) > maxIndexBytes || strings.Count(shortened, "\n") > maxIndexLines
			})
			content = renderIndex(notes, listed)
		}
		files = append(files, tooladapter.File{Path: machinelayout.NotesIndex(project), Content: []byte(content)})
	}
	return files
}

func noteTopics(entries []tooladapter.Entry) map[string]string {
	known := map[string]topics.Topic{}
	for _, entry := range entries {
		place := layout.Classify(entry.Path)
		if place.Kind != layout.KindTopic {
			continue
		}
		topic, err := topics.Parse(place.Name, entry.Content)
		if err != nil {
			continue
		}
		known[place.Name] = topic
	}

	groups := map[string]string{}
	depths := map[string]int{}
	for _, slug := range slices.Sorted(maps.Keys(known)) {
		depth := topicDepth(known, slug)
		for _, note := range known[slug].Entries {
			if _, grouped := groups[note]; !grouped || depth > depths[note] {
				groups[note] = slug
				depths[note] = depth
			}
		}
	}
	return groups
}

func topicDepth(known map[string]topics.Topic, slug string) int {
	visited := map[string]bool{slug: true}
	for parent := known[slug].Parent; !visited[parent]; parent = known[parent].Parent {
		if _, exists := known[parent]; !exists {
			break
		}
		visited[parent] = true
	}
	return len(visited) - 1
}

func notesByProject(entries []tooladapter.Entry, groups map[string]string) map[string][]indexedNote {
	projects := map[string][]indexedNote{}
	for _, entry := range entries {
		place := layout.Classify(entry.Path)
		if place.Kind != layout.KindNote {
			continue
		}
		note := indexedNote{file: place.File, group: cmp.Or(groups[entry.Path], otherGroup)}
		if doc, err := frontmatter.Parse(entry.Content); err == nil {
			note.updated = doc.Updated
		}
		projects[place.Project] = append(projects[place.Project], note)
	}
	return projects
}

func renderIndex(newestFirst []indexedNote, listed int) string {
	names := map[string][]string{}
	for _, note := range newestFirst[:listed] {
		names[note.group] = append(names[note.group], note.file)
	}

	var content strings.Builder
	content.WriteString(indexIntro)
	for _, group := range slices.SortedFunc(maps.Keys(names), compareGroups) {
		slices.Sort(names[group])
		content.WriteString("## " + group + "\n- " + strings.Join(names[group], ", ") + "\n")
	}

	switch older := len(newestFirst) - listed; {
	case older == 1:
		content.WriteString("1 older note is not listed. List this folder to see it.\n")
	case older > 1:
		content.WriteString(strconv.Itoa(older) + " older notes are not listed. List this folder to see them.\n")
	}
	return content.String()
}

func compareGroups(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == otherGroup:
		return 1
	case b == otherGroup:
		return -1
	}
	return strings.Compare(a, b)
}
