package dream

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/guardrails"
	"claude-memory-sync/internal/layout"
)

const (
	reasonInvalidName    = "invalid file name"
	reasonNoEntry        = "no such entry"
	reasonUsed           = "file already used by another change"
	reasonInvalidMerge   = "invalid merge"
	reasonInvalidRewrite = "invalid rewrite"
	reasonTypeChanged    = "rewrite changes the entry type"
	reasonUnknownTarget  = "unknown target project"
	reasonTargetMissing  = "target entry missing"
	reasonTargetExists   = "target entry exists"
	reasonProtected      = "feedback and unknown-type entries are exempt"
	reasonSupersededRef  = "superseded reference missing"
	reasonNotNewer       = "replacement is not newer"
	reasonNotPreference  = "only a newer preference replaces a feedback entry"
	reasonLiftedRef      = "lifted reference missing"
	reasonArchiveReason  = "invalid archive reason"
	reasonUnknownKind    = "unknown change kind"
)

type Entry struct {
	Type    string
	Updated time.Time
}

type Facts struct {
	WorkDir  string
	Project  string
	Entries  map[string]Entry
	Projects []string

	ReservesNoteFile func(file string) bool
}

type Rejected struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

func ReadEntries(workDir, project string) (map[string]Entry, error) {
	dir := filepath.Join(workDir, filepath.FromSlash(layout.NotesDir(project)))
	dirEntries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return map[string]Entry{}, nil
	}
	if err != nil {
		return nil, domain.Error(err, "read memory directory failed")
	}

	entries := make(map[string]Entry, len(dirEntries))
	for _, dirEntry := range dirEntries {
		if !isMemoryEntry(dirEntry) {
			continue
		}
		name := dirEntry.Name()
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, domain.Error(err, "read memory entry failed")
		}
		doc, err := frontmatter.Parse(content)
		if err != nil {
			entries[name] = Entry{}
			continue
		}
		entries[name] = Entry{Type: doc.Type, Updated: doc.Updated}
	}
	return entries, nil
}

func isMemoryEntry(dirEntry fs.DirEntry) bool {
	name := dirEntry.Name()
	return dirEntry.Type().IsRegular() && strings.HasSuffix(name, ".md")
}

type validator struct {
	facts Facts
	used  map[string]bool
	refs  map[string]bool

	rewritten map[string]bool
}

func Validate(changes []Change, facts Facts) ([]Change, []Rejected) {
	v := &validator{facts: facts, used: map[string]bool{}, refs: map[string]bool{}, rewritten: map[string]bool{}}
	accepted := []Change{}
	rejected := []Rejected{}

	for _, change := range changes {
		reason := v.check(change)
		if reason != "" {
			rejected = append(rejected, Rejected{File: change.File, Reason: reason})
			continue
		}
		accepted = append(accepted, change)
		if change.Kind == KindRewrite {
			v.rewritten[change.File] = true
			continue
		}
		v.used[change.File] = true
		for _, name := range change.From {
			v.used[name] = true
		}
		if change.Kind == KindArchive && change.Reason == archive.ReasonSuperseded {
			v.refs[change.Ref] = true
		}
	}
	return accepted, rejected
}

func (v *validator) checkNames(change Change) string {
	names := append([]string{change.File}, change.From...)
	entryNames := slices.Clone(names)
	if change.Kind == KindArchive && change.Reason == archive.ReasonSuperseded {
		names = append(names, change.Ref)
	}
	for _, name := range names {
		normalized, err := guardrails.NormalizeFilename(name, v.facts.ReservesNoteFile)
		if err != nil || normalized != name {
			return reasonInvalidName
		}
	}
	for _, name := range entryNames {
		if _, ok := v.facts.Entries[name]; !ok {
			return reasonNoEntry
		}
	}
	return ""
}

func (v *validator) check(change Change) string {
	if reason := v.checkNames(change); reason != "" {
		return reason
	}
	if reason := v.checkUsage(change); reason != "" {
		return reason
	}

	switch change.Kind {
	case KindMerge:
		return checkMerge(change)
	case KindRewrite:
		return v.checkRewrite(change)
	case KindMergeInto:
		return v.checkMergeInto(change)
	case KindMove:
		return v.checkMove(change)
	case KindArchive:
		return v.checkArchive(change)
	}
	return reasonUnknownKind
}

func (v *validator) fileUsed(change Change) bool {
	if v.used[change.File] || v.rewritten[change.File] {
		return true
	}
	return change.Kind != KindMerge && change.Kind != KindRewrite && v.refs[change.File]
}

func (v *validator) checkUsage(change Change) string {
	if v.fileUsed(change) {
		return reasonUsed
	}
	for _, name := range change.From {
		if v.used[name] || v.refs[name] || v.rewritten[name] {
			return reasonUsed
		}
	}
	if change.Kind == KindArchive && change.Reason == archive.ReasonSuperseded && v.used[change.Ref] {
		return reasonUsed
	}
	return ""
}

func checkMerge(change Change) string {
	if len(change.From) == 0 || slices.Contains(change.From, change.File) {
		return reasonInvalidMerge
	}
	return checkContent(change.Content)
}

func checkContent(content []byte) string {
	if err := guardrails.ValidateFrontmatter(content); err != nil {
		return err.Error()
	}
	if err := guardrails.ScanSecrets(content); err != nil {
		return err.Error()
	}
	if err := guardrails.ScanHidden(content); err != nil {
		return err.Error()
	}
	return ""
}

func (v *validator) checkRewrite(change Change) string {
	if len(change.From) > 0 || change.Target != "" || change.Reason != "" || change.Ref != "" {
		return reasonInvalidRewrite
	}
	if reason := checkContent(change.Content); reason != "" {
		return reason
	}
	doc, err := frontmatter.Parse(change.Content)
	if err != nil || doc.Type != v.facts.Entries[change.File].Type {
		return reasonTypeChanged
	}
	return ""
}

func (v *validator) checkMergeInto(change Change) string {
	if len(change.From) > 0 || change.Reason != "" || change.Ref != "" {
		return reasonInvalidMerge
	}
	if !slices.Contains(v.facts.Projects, change.Target) || change.Target == v.facts.Project {
		return reasonUnknownTarget
	}
	destination := filepath.Join(v.facts.WorkDir, filepath.FromSlash(layout.Note(change.Target, change.File)))
	info, err := os.Lstat(destination)
	if err != nil || !info.Mode().IsRegular() {
		return reasonTargetMissing
	}
	return checkContent(change.Content)
}

func (v *validator) checkMove(change Change) string {
	if !slices.Contains(v.facts.Projects, change.Target) || change.Target == v.facts.Project {
		return reasonUnknownTarget
	}
	destination := filepath.Join(v.facts.WorkDir, filepath.FromSlash(layout.Note(change.Target, change.File)))
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		return reasonTargetExists
	}
	return ""
}

func (v *validator) checkArchive(change Change) string {
	noteType := v.facts.Entries[change.File].Type
	preference := noteType == frontmatter.TypeFeedback
	replaceable := change.Reason == archive.ReasonLifted || preference && change.Reason == archive.ReasonSuperseded
	if frontmatter.Protected(noteType) && !replaceable {
		return reasonProtected
	}
	if reason := v.checkArchiveRef(change); reason != "" || change.Reason != archive.ReasonSuperseded {
		return reason
	}
	return v.checkSuperseded(change)
}

func (v *validator) checkSuperseded(change Change) string {
	archivedEntry, replacement := v.facts.Entries[change.File], v.facts.Entries[change.Ref]
	if archivedEntry.Type == frontmatter.TypeFeedback && replacement.Type != frontmatter.TypeFeedback {
		return reasonNotPreference
	}
	if archivedEntry.Updated.IsZero() || !replacement.Updated.After(archivedEntry.Updated) {
		return reasonNotNewer
	}
	return ""
}

func (v *validator) checkArchiveRef(change Change) string {
	switch change.Reason {
	case archive.ReasonSuperseded:
		if _, ok := v.facts.Entries[change.Ref]; !ok || change.Ref == change.File {
			return reasonSupersededRef
		}
	case archive.ReasonLifted:
		if !v.liftedRefExists(change.Ref) {
			return reasonLiftedRef
		}
	case archive.ReasonExpired, archive.ReasonUnused:
		if change.Ref != "" {
			return reasonArchiveReason
		}
	default:
		return reasonArchiveReason
	}
	return ""
}

func (v *validator) liftedRefExists(ref string) bool {
	if path.Clean(ref) != ref {
		return false
	}
	if !layout.Within(ref, layout.RulesDir()) && !layout.Within(ref, layout.SkillsDir()) {
		return false
	}
	info, err := os.Lstat(filepath.Join(v.facts.WorkDir, filepath.FromSlash(ref)))
	return err == nil && info.Mode().IsRegular()
}
