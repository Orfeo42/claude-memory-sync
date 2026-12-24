package storelinks

import (
	"maps"
	"slices"
)

type Entry struct {
	ID      string
	Project string
	Name    string
	Stem    string
}

type Index struct {
	byName   map[string]map[string][]string
	byStem   map[string]map[string][]string
	projects []string
}

func NewIndex(entries []Entry) Index {
	i := Index{byName: map[string]map[string][]string{}, byStem: map[string]map[string][]string{}}
	projects := map[string]bool{}
	for _, entry := range entries {
		add(i.byName, entry.Project, entry.Name, entry.ID)
		add(i.byStem, entry.Project, entry.Stem, entry.ID)
		if entry.Project != "" {
			projects[entry.Project] = true
		}
	}
	i.projects = slices.Sorted(maps.Keys(projects))
	return i
}

func add(index map[string]map[string][]string, project, key, id string) {
	if index[project] == nil {
		index[project] = map[string][]string{}
	}
	index[project][key] = append(index[project][key], id)
}

func (i Index) exact(project, slug string) []string {
	if ids := i.byName[project][slug]; len(ids) > 0 {
		return ids
	}
	return i.byStem[project][slug]
}

func (i Index) others(project, slug string) []string {
	var ids []string
	for _, other := range i.projects {
		if other == project {
			continue
		}
		ids = append(ids, i.byName[other][slug]...)
		for _, id := range i.byStem[other][slug] {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (i Index) Resolve(project, slug string) ([]string, bool) {
	if project != "" {
		if ids := i.exact(project, slug); len(ids) > 0 {
			return ids, false
		}
	}
	if ids := i.exact("", slug); len(ids) > 0 {
		return ids, false
	}
	return i.others(project, slug), true
}
