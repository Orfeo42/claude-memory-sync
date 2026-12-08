package dream

import (
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/knowgraph"
)

var (
	memoryPathPattern = regexp.MustCompile(`^projects/([^/]+)/memory/[^/]+\.md$`)
	rulePathPattern   = regexp.MustCompile(`^global/rules/[^/]+\.md$`)
)

func ruleCites(text, project string) bool {
	return strings.Contains(text, project+"/")
}

func Scope(workDir string, changed []string, graph knowgraph.Graph) ([]string, error) {
	changed = slices.DeleteFunc(slices.Clone(changed), func(file string) bool { return path.Base(file) == "MEMORY.md" })
	memoryProjects := map[string]bool{}
	for _, node := range graph.Nodes {
		if node.Kind == knowgraph.KindMemory {
			memoryProjects[node.Project] = true
		}
	}

	scope := map[string]bool{}
	addChangedProjects(scope, changed)
	addLinkedProjects(scope, changed, graph)
	if err := addCitingProjects(scope, workDir, changed, memoryProjects); err != nil {
		return nil, err
	}

	for project := range scope {
		if !memoryProjects[project] {
			delete(scope, project)
		}
	}
	return slices.Sorted(maps.Keys(scope)), nil
}

func addChangedProjects(scope map[string]bool, changed []string) {
	for _, file := range changed {
		if match := memoryPathPattern.FindStringSubmatch(file); match != nil {
			scope[match[1]] = true
		}
	}
}

func addLinkedProjects(scope map[string]bool, changed []string, graph knowgraph.Graph) {
	changedSet := map[string]bool{}
	for _, file := range changed {
		changedSet[file] = true
	}
	addEdgeProjects(scope, changedSet, graph)
	addSameNameProjects(scope, changedSet, graph)
}

func addEdgeProjects(scope, changedSet map[string]bool, graph knowgraph.Graph) {
	projects := make(map[string]string, len(graph.Nodes))
	for _, node := range graph.Nodes {
		projects[node.ID] = node.Project
	}

	for _, edge := range graph.Edges {
		if !edge.CrossProject {
			continue
		}
		if changedSet[edge.Source] {
			scope[projects[edge.Target]] = true
		}
		if changedSet[edge.Target] {
			scope[projects[edge.Source]] = true
		}
	}
}

func addSameNameProjects(scope, changedSet map[string]bool, graph knowgraph.Graph) {
	for _, node := range graph.Nodes {
		if node.Kind != knowgraph.KindMemory || node.Name == "" || !changedSet[node.ID] {
			continue
		}
		for _, other := range graph.Nodes {
			if other.Kind == knowgraph.KindMemory && other.ID != node.ID && other.Name == node.Name {
				scope[other.Project] = true
			}
		}
	}
}

func addCitingProjects(scope map[string]bool, workDir string, changed []string, memoryProjects map[string]bool) error {
	for _, file := range changed {
		if !rulePathPattern.MatchString(file) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(workDir, filepath.FromSlash(file)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return domain.Error(err, "read changed rule failed")
		}
		for project := range memoryProjects {
			if ruleCites(string(text), project) {
				scope[project] = true
			}
		}
	}
	return nil
}

func RulesCiting(workDir, project string) (string, error) {
	dir := filepath.Join(workDir, "global", "rules")
	dirEntries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", domain.Error(err, "read rules directory failed")
	}

	var out strings.Builder
	for _, dirEntry := range dirEntries {
		name := dirEntry.Name()
		if !dirEntry.Type().IsRegular() || !strings.HasSuffix(name, ".md") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", domain.Error(err, "read rule failed")
		}
		if !ruleCites(string(content), project) {
			continue
		}
		out.WriteString("--- global/rules/" + name + " ---\n" + strings.TrimRight(string(content), "\n") + "\n")
	}
	return out.String(), nil
}

func Namesakes(workDir, project string, projects []string) (string, error) {
	entries, err := ReadEntries(workDir, project)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	for _, file := range slices.Sorted(maps.Keys(entries)) {
		for _, other := range projects {
			if other == project {
				continue
			}
			namesake := filepath.Join(workDir, "projects", other, "memory", file)
			info, err := os.Lstat(namesake)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			content, err := os.ReadFile(namesake)
			if err != nil {
				return "", domain.Error(err, "read namesake entry failed", slog.String("project", other), slog.String("file", file))
			}
			out.WriteString("--- " + other + "/" + file + " ---\n" + strings.TrimRight(string(content), "\n") + "\n")
		}
	}
	return out.String(), nil
}

func NamesakeProjects(workDir string, projects []string) ([]string, error) {
	owners := map[string][]string{}
	for _, project := range projects {
		entries, err := ReadEntries(workDir, project)
		if err != nil {
			return nil, err
		}
		for file := range entries {
			owners[file] = append(owners[file], project)
		}
	}

	shared := map[string]bool{}
	for _, keys := range owners {
		if len(keys) < 2 {
			continue
		}
		for _, key := range keys {
			shared[key] = true
		}
	}
	return slices.AppendSeq(make([]string, 0, len(shared)), slices.Values(slices.Sorted(maps.Keys(shared)))), nil
}
