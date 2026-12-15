package storemigrate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/gitutil/gittest"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/storemigrate"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
	"claude-memory-sync/internal/tooladapter/supported"
)

const (
	archivedBody   = "---\nname: old\nmetadata:\n  type: project\n---\nOld body\n"
	noteAContent   = "---\nname: note-a\nmetadata:\n  type: feedback\n---\nSee [[projects/alpha-project/memory/note-b.md]]\n"
	topicContent   = "---\nname: alpha-topic\nmetadata:\n  type: topic\n---\nCites [[projects/alpha-project/memory/note-a.md]]\n"
	ruleWithPaths  = "---\npaths: \"**/*.go\"\n---\nGo rule\n"
	agentContent   = "---\nname: reviewer\nmodel: opus\n---\nReview\n"
	skillContent   = "---\nname: deploy\ndescription: Deploy\n---\nSteps\n"
	updatedNoteB   = "Changed note b\n"
	migrationTrees = 13
)

var seedTime = time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)

func archivedFileContent() string {
	sum := sha256.Sum256([]byte(archivedBody))
	return "<!-- archived\nreason: expired\ndetail: stale\nrun: run-1\nat: 2026-12-06T03:00:00Z\nsha256: " +
		hex.EncodeToString(sum[:]) + "\n-->\n" + archivedBody
}

func legacyFiles() map[string]string {
	return map[string]string{
		"global/CLAUDE.md":                             "# Alpha instructions\n",
		"global/rules/go.md":                           ruleWithPaths,
		"global/rules/plain.md":                        "Plain rule\n",
		"global/skills/deploy/SKILL.md":                skillContent,
		"global/skills/deploy/helper.sh":               "echo deploy\n",
		"global/agents/reviewer.md":                    agentContent,
		"global/commands/x.md":                         "command\n",
		"projects/alpha-project/memory/note-a.md":      noteAContent,
		"projects/alpha-project/memory/note-b.md":      "Plain note b\n",
		"projects/alpha-project/memory/MEMORY.md":      "- [note-a](note-a.md)\n",
		"projects/beta-project/memory/note-c.md":       "Plain note c\n",
		"projects/beta-project/memory/MEMORY.md":       "- [note-c](note-c.md)\n",
		"topics/alpha-topic.md":                        topicContent,
		"topics/INDEX.md":                              "# Topics\n",
		"archive/projects/alpha-project/memory/old.md": archivedFileContent(),
		"roots/scripts/run.sh":                         "echo alpha\n",
		"sync.yaml":                                    "conflict: local\n",
	}
}

func bytesOf(files map[string]string) map[string][]byte {
	out := make(map[string][]byte, len(files))
	for p, content := range files {
		out[p] = []byte(content)
	}
	return out
}

func newConverter() machinestore.Converter {
	return machinestore.New(supported.Registry())
}

type shiftedAdapter struct {
	claude.Adapter
}

func (a shiftedAdapter) FromKnowledge(entries []tooladapter.Entry) ([]tooladapter.File, error) {
	files, err := a.Adapter.FromKnowledge(entries)
	for i := range files {
		files[i].Content = append(files[i].Content, '!')
	}
	return files, err
}

func shiftedConverter() machinestore.Converter {
	return machinestore.New(tooladapter.NewRegistry(shiftedAdapter{}))
}

type seeded struct {
	opts      storemigrate.Options
	canonical string
	head      string
}

func seedLegacyStore(t *testing.T) seeded {
	t.Helper()
	reposDir := t.TempDir()
	canonical := filepath.Join(reposDir, "canonical.git")
	gittest.InitBareRepo(t, canonical)
	head := gittest.CommitFiles(t, canonical, legacyFiles(), "seed", seedTime)
	return seeded{
		opts: storemigrate.Options{
			ReposDir:  reposDir,
			WorkDir:   filepath.Join(t.TempDir(), "work"),
			LockPath:  filepath.Join(reposDir, "canonical.lock"),
			Converter: newConverter(),
		},
		canonical: canonical,
		head:      head,
	}
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(gittest.RunGit(t, dir, nil, args...))
}

func treePaths(t *testing.T, canonical, rev string) []string {
	t.Helper()
	out := gitOutput(t, canonical, "ls-tree", "-r", "--name-only", rev)
	require.NotEmpty(t, out)
	return strings.Split(out, "\n")
}

func blob(t *testing.T, canonical, rev, path string) string {
	t.Helper()
	return gittest.RunGit(t, canonical, nil, "show", rev+":"+path)
}
