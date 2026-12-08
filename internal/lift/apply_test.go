package lift

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertMoved(t *testing.T, dir, project, file string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "projects", project, "memory", file)); !os.IsNotExist(err) {
		t.Errorf("%s/%s still in memory: %v", project, file, err)
	}
	if got := readFile(t, dir, "archive/projects/"+project+"/memory/"+file); got == "" {
		t.Errorf("%s/%s not archived", project, file)
	}
}

func opts(dir string) ApplyOptions {
	return ApplyOptions{WorkDir: dir, RunID: "run-1", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
}

func TestApplySkill(t *testing.T) {
	dir := newWorkDir(t)
	op := skillOp("deploy-app", noteApp, noteLib)

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"archive/projects/HOME-dev-app/memory/deploy.md",
		"archive/projects/HOME-dev-lib/memory/release.md",
		"global/skills/deploy-app/SKILL.md",
		noteApp,
		noteLib,
	}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, op.Target) != string(op.Content) {
		t.Error("target content differs")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
	assertMoved(t, dir, "HOME-dev-lib", "release.md")
	if _, err := os.Stat(filepath.Join(dir, "projects/HOME-dev-app/memory/other.md")); err != nil {
		t.Errorf("untouched note gone: %v", err)
	}
}

func TestApplyRuleOverwrite(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, "global/rules/go.md", "old\n")
	op := ruleOp("go.md", "new\n", noteApp)

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"archive/projects/HOME-dev-app/memory/deploy.md", "global/rules/go.md", noteApp}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, "global/rules/go.md") != "new\n" {
		t.Error("rule not overwritten")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
}

func TestApplyCovered(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, "global/rules/git.md", "rule\n")
	op := Op{Kind: KindCovered, Target: "global/rules/git.md", Covers: []string{noteApp, noteLib}}

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"archive/projects/HOME-dev-app/memory/deploy.md",
		"archive/projects/HOME-dev-lib/memory/release.md",
		noteApp,
		noteLib,
	}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, "global/rules/git.md") != "rule\n" {
		t.Error("covering file changed")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
}

func TestApplyUnchanged(t *testing.T) {
	dir := newWorkDir(t)
	op := ruleOp("go.md", "same\n", noteApp)
	writeFile(t, dir, "global/rules/go.md", "same\n")

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"archive/projects/HOME-dev-app/memory/deploy.md", noteApp}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

func TestApplyErrors(t *testing.T) {
	dir := newWorkDir(t)
	if _, err := Apply(opts(dir), ruleOp("go.md", "x\n", "projects/HOME-dev-app/memory/ghost.md")); err == nil {
		t.Error("missing cover: want error")
	}
	if _, err := Apply(opts(dir), ruleOp("go.md", "x\n", "global/rules/x.md")); err == nil {
		t.Error("bad cover path: want error")
	}
	if _, err := Apply(opts(dir), ruleOp("../../../escape.md", "x\n", noteApp)); err == nil {
		t.Error("escaping target: want error")
	}
}

func TestApplyNoCovers(t *testing.T) {
	dir := newWorkDir(t)
	op := skillOp("deploy-app")
	op.Sources = []string{noteApp, noteLib}

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{op.Target}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, op.Target) != string(op.Content) {
		t.Error("skill not written")
	}
	if readFile(t, dir, noteApp) != "note of alice\n" {
		t.Error("source note touched")
	}
}
