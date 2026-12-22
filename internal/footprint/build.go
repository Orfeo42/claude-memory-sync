package footprint

import (
	"cmp"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/library"
)

func Build(workDir string, now time.Time) (Report, error) {
	info, err := os.Stat(workDir)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, domain.Error(domain.ErrNotFound, "work dir not found", slog.String("work_dir", workDir))
	}
	if err != nil {
		return Report{}, domain.Error(err, "stat work dir", slog.String("work_dir", workDir))
	}
	if !info.IsDir() {
		return Report{}, domain.Error(domain.ErrNotFound, "work dir is not a directory", slog.String("work_dir", workDir))
	}

	projects, err := buildProjects(workDir)
	if err != nil {
		return Report{}, domain.WrapError(err, slog.String("work_dir", workDir))
	}
	global, err := buildGlobal(workDir)
	if err != nil {
		return Report{}, domain.WrapError(err, slog.String("work_dir", workDir))
	}

	return Report{
		GeneratedAt: now,
		Projects:    projects,
		Global:      global,
	}, nil
}

func readDir(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read dir", slog.String("dir", dir))
	}
	return entries, nil
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.Error(err, "lstat file", slog.String("path", path))
	}
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, domain.Error(err, "read file", slog.String("path", path))
	}
	return data, nil
}

func buildProjects(workDir string) ([]Project, error) {
	root := filepath.Join(workDir, filepath.FromSlash(layout.ProjectsDir()))
	dirs, err := readDir(root)
	if err != nil {
		return nil, err
	}

	projects := []Project{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		memDir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir(d.Name())))
		memInfo, err := os.Lstat(memDir)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !memInfo.IsDir()) {
			continue
		}
		if err != nil {
			return nil, domain.Error(err, "lstat memory dir", slog.String("path", memDir))
		}
		project, err := buildProject(d.Name(), memDir)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}

	sort.Slice(projects, func(i, j int) bool {
		if projects[i].NotesBytes != projects[j].NotesBytes {
			return projects[i].NotesBytes > projects[j].NotesBytes
		}
		return projects[i].Key < projects[j].Key
	})
	return projects, nil
}

func buildProject(key, memDir string) (Project, error) {
	files, err := readDir(memDir)
	if err != nil {
		return Project{}, err
	}

	project := Project{Key: key}
	for _, f := range files {
		if !f.Type().IsRegular() || layout.Classify(layout.Note(key, f.Name())).Kind != layout.KindNote {
			continue
		}
		info, err := f.Info()
		if err != nil {
			return Project{}, domain.Error(err, "stat note", slog.String("path", filepath.Join(memDir, f.Name())))
		}
		project.Entries++
		project.NotesBytes += info.Size()
	}
	return project, nil
}

func buildGlobal(workDir string) (Global, error) {
	instructions, err := readRegular(filepath.Join(workDir, filepath.FromSlash(layout.Instructions())))
	if err != nil {
		return Global{}, err
	}
	global, err := buildRules(filepath.Join(workDir, filepath.FromSlash(layout.RulesDir())))
	if err != nil {
		return Global{}, err
	}
	global.InstructionsBytes = len(instructions)
	global.Skills, err = countSkills(filepath.Join(workDir, filepath.FromSlash(layout.SkillsDir())))
	if err != nil {
		return Global{}, err
	}
	return global, nil
}

func compareRules(a, b RuleEntry) int {
	return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Path, b.Path))
}

func buildRules(rulesDir string) (Global, error) {
	global := Global{
		RulesUnconditional: []string{},
		RulesScoped:        []string{},
		UnconditionalRules: []RuleEntry{},
		ScopedRules:        []RuleEntry{},
	}
	rules, err := readDir(rulesDir)
	if err != nil {
		return Global{}, err
	}
	for _, r := range rules {
		if !r.Type().IsRegular() || !strings.HasSuffix(r.Name(), ".md") {
			continue
		}
		data, err := readRegular(filepath.Join(rulesDir, r.Name()))
		if err != nil {
			return Global{}, err
		}
		doc, err := frontmatter.Parse(data)
		if err != nil {
			doc = frontmatter.Document{}
		}
		path := layout.Rule(r.Name())
		entry := RuleEntry{Path: path, Name: library.NameOf(path, library.KindRule, doc), Bytes: len(data)}
		if len(doc.AppliesTo) > 0 {
			entry.AppliesTo = doc.AppliesTo
			global.ScopedRules = append(global.ScopedRules, entry)
			global.RulesScoped = append(global.RulesScoped, r.Name())
			global.RulesScopedBytes += len(data)
			continue
		}
		global.UnconditionalRules = append(global.UnconditionalRules, entry)
		global.RulesUnconditional = append(global.RulesUnconditional, r.Name())
		global.RulesUnconditionalBytes += len(data)
	}
	sort.Strings(global.RulesScoped)
	sort.Strings(global.RulesUnconditional)
	slices.SortFunc(global.ScopedRules, compareRules)
	slices.SortFunc(global.UnconditionalRules, compareRules)
	return global, nil
}

func countSkills(skillsDir string) (int, error) {
	skills, err := readDir(skillsDir)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, s := range skills {
		if !s.IsDir() {
			continue
		}
		skillMD, err := readRegular(filepath.Join(skillsDir, s.Name(), layout.SkillFileName()))
		if err != nil {
			return 0, err
		}
		if skillMD != nil {
			count++
		}
	}
	return count, nil
}
