package storemigrate

import (
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/archive"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
)

type migrateError string

func (e migrateError) Error() string {
	return string(e)
}

const (
	ErrConflictingTargets migrateError = "two files migrate to the same store path"
	ErrRoundTripMismatch  migrateError = "migrated store does not render back to the old machine files"
	ErrDirtyWorkTree      migrateError = "work tree has uncommitted changes"
	ErrUnpushedWork       migrateError = "work clone holds commits the store does not have"
	ErrNotMigrated        migrateError = "no store migration to revert"
	ErrLaterCommits       migrateError = "commits exist after the store migration"
)

const (
	archiveDirName = "archive"
	pathSeparator  = "/"

	notesIndexSegments = 4
)

type Move struct {
	From    string
	To      string
	Content []byte
}

type Plan struct {
	Moves    []Move
	Dropped  []string
	Kept     []string
	Unplaced []string
}

func (p Plan) Pending() bool {
	return len(p.Moves) > 0 || len(p.Dropped) > 0
}

func isLegacy(p string) bool {
	first, _, _ := strings.Cut(p, pathSeparator)
	legacy := []string{
		machinelayout.SharedDir(),
		machinelayout.ProjectsDir(),
		machinelayout.TopicsDir(),
		machinelayout.PlainDir(),
		archiveDirName,
	}
	return slices.Contains(legacy, first)
}

func NeedsMigration(paths []string) bool {
	return slices.ContainsFunc(paths, isLegacy)
}

func isNotesIndex(p string) bool {
	segments := strings.Split(p, pathSeparator)
	return len(segments) == notesIndexSegments && p == machinelayout.NotesIndex(segments[1])
}

func PlanTree(files map[string][]byte, converter machinestore.Converter) (Plan, error) {
	var plan Plan
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if err := planFile(&plan, p, files[p], converter); err != nil {
			return Plan{}, err
		}
	}
	slices.SortFunc(plan.Moves, func(a, b Move) int {
		return strings.Compare(a.From, b.From)
	})
	if err := checkTargets(plan); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

func planFile(plan *Plan, p string, content []byte, converter machinestore.Converter) error {
	if !isLegacy(p) {
		plan.Kept = append(plan.Kept, p)
		return nil
	}
	if isNotesIndex(p) {
		plan.Dropped = append(plan.Dropped, p)
		return nil
	}
	moves, err := convertLegacy(p, content, converter)
	if err != nil {
		return err
	}
	if len(moves) == 0 {
		plan.Unplaced = append(plan.Unplaced, p)
		return nil
	}
	plan.Moves = append(plan.Moves, moves...)
	return nil
}

func checkTargets(plan Plan) error {
	seen := map[string]bool{}
	for _, kept := range plan.Kept {
		seen[kept] = true
	}
	for _, move := range plan.Moves {
		if seen[move.To] {
			return domain.Error(ErrConflictingTargets, "check migration targets failed", slog.String("path", move.To))
		}
		seen[move.To] = true
	}
	return nil
}

func convertLegacy(p string, content []byte, converter machinestore.Converter) ([]Move, error) {
	if rest, ok := strings.CutPrefix(p, archiveDirName+pathSeparator); ok {
		return convertArchived(p, rest, content, converter), nil
	}
	if rest, ok := strings.CutPrefix(p, machinelayout.PlainDir()+pathSeparator); ok {
		name, relative, found := strings.Cut(rest, pathSeparator)
		if !found || relative == "" {
			return nil, nil
		}
		return []Move{{From: p, To: layout.PlainFile(name, relative), Content: content}}, nil
	}
	entries, err := machineFileToEntries(p, content, converter)
	if isUnplaceable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, domain.WrapError(err, slog.String("path", p))
	}
	moves := make([]Move, 0, len(entries))
	for _, entry := range entries {
		moves = append(moves, Move{From: p, To: entry.Path, Content: entry.Content})
	}
	return moves, nil
}

func machineFileToEntries(p string, content []byte, converter machinestore.Converter) ([]tooladapter.Entry, error) {
	if machinelayout.IsTopicPage(p) || machinelayout.IsTopicsIndex(p) {
		return claude.New().ToKnowledge(tooladapter.File{Path: p, Content: content})
	}
	return converter.MachineFileToStoreEntries(synclist.DefaultClient(), p, content)
}

func isUnplaceable(err error) bool {
	return errors.Is(err, tooladapter.ErrUnknownPath) ||
		errors.Is(err, tooladapter.ErrMalformed) ||
		errors.Is(err, machinestore.ErrUnmanagedPath)
}

func convertArchived(p, rest string, content []byte, converter machinestore.Converter) []Move {
	note, ok := machinelayout.NoteFile(rest)
	if !ok {
		return nil
	}
	moved := Move{From: p, To: layout.ArchivedNote(note.Project, note.File), Content: content}
	if _, err := archive.Body(content); err != nil {
		return []Move{moved}
	}
	moved.Content = archivedDetailToStorePath(archivedBodyToStore(content, note, converter), converter)
	return []Move{moved}
}

func archivedBodyToStore(content []byte, note machinelayout.NotePath, converter machinestore.Converter) []byte {
	body, err := archive.Body(content)
	if err != nil {
		return content
	}
	entries, err := converter.MachineFileToStoreEntries(synclist.DefaultClient(), machinelayout.Note(note.Project, note.File), body)
	if err != nil || len(entries) != 1 {
		return content
	}
	rebuilt, err := archive.WithBody(content, entries[0].Content)
	if err != nil {
		return content
	}
	return rebuilt
}

func archivedDetailToStorePath(content []byte, converter machinestore.Converter) []byte {
	rec, err := archive.Read(content)
	if err != nil {
		return content
	}
	storePath, placed := converter.MachinePathToStorePath(synclist.DefaultClient(), rec.Detail)
	if !placed {
		return content
	}
	rebuilt, err := archive.WithDetail(content, storePath)
	if err != nil {
		return content
	}
	return rebuilt
}
