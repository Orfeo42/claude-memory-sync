package lift

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"claude-memory-sync/internal/layout"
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
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(layout.Note(project, file)))); !os.IsNotExist(err) {
		t.Errorf("%s/%s still in memory: %v", project, file, err)
	}
	if got := readFile(t, dir, layout.ArchivedNote(project, file)); got == "" {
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
		layout.ArchivedNote("HOME-dev-app", "deploy.md"),
		layout.ArchivedNote("HOME-dev-lib", "release.md"),
		layout.Skill("deploy-app"),
		noteApp,
		noteLib,
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, op.Target) != string(op.Content) {
		t.Error("target content differs")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
	assertMoved(t, dir, "HOME-dev-lib", "release.md")
	if _, err := os.Stat(filepath.Join(dir, layout.Note("HOME-dev-app", "other.md"))); err != nil {
		t.Errorf("untouched note gone: %v", err)
	}
}

func TestApplyRuleOverwrite(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, layout.Rule("go.md"), "old\n")
	op := ruleOp("go.md", "new\n", noteApp)

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{layout.ArchivedNote("HOME-dev-app", "deploy.md"), layout.Rule("go.md"), noteApp}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, layout.Rule("go.md")) != "new\n" {
		t.Error("rule not overwritten")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
}

func TestApplyCovered(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, layout.Rule("git.md"), "rule\n")
	op := Op{Kind: KindCovered, Target: layout.Rule("git.md"), Covers: []string{noteApp, noteLib}}

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		layout.ArchivedNote("HOME-dev-app", "deploy.md"),
		layout.ArchivedNote("HOME-dev-lib", "release.md"),
		noteApp,
		noteLib,
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	if readFile(t, dir, layout.Rule("git.md")) != "rule\n" {
		t.Error("covering file changed")
	}
	assertMoved(t, dir, "HOME-dev-app", "deploy.md")
}

func TestApplyUnchanged(t *testing.T) {
	dir := newWorkDir(t)
	op := ruleOp("go.md", "same\n", noteApp)
	writeFile(t, dir, layout.Rule("go.md"), "same\n")

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{layout.ArchivedNote("HOME-dev-app", "deploy.md"), noteApp}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

func TestApplyErrors(t *testing.T) {
	dir := newWorkDir(t)
	if _, err := Apply(opts(dir), ruleOp("go.md", "x\n", layout.Note("HOME-dev-app", "ghost.md"))); err == nil {
		t.Error("missing cover: want error")
	}
	if _, err := Apply(opts(dir), ruleOp("go.md", "x\n", layout.Rule("x.md"))); err == nil {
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

func TestApplyUnlinksCoveredNotes(t *testing.T) {
	dir := newWorkDir(t)
	writeFile(t, dir, noteApp2, "see [[deploy]] first\n")
	op := ruleOp("go.md", "new\n", noteApp)

	got, err := Apply(opts(dir), op)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, noteApp2) {
		t.Errorf("paths = %v, want %s", got, noteApp2)
	}
	if readFile(t, dir, noteApp2) != "see deploy first\n" {
		t.Errorf("link to the covered note left: %q", readFile(t, dir, noteApp2))
	}
}
