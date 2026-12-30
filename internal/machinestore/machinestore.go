package machinestore

import (
	"bytes"
	"log/slog"
	"path"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/tooladapter"
)

type storeError string

func (e storeError) Error() string {
	return string(e)
}

const ErrUnmanagedPath storeError = "machine path belongs to no sync root"

const (
	reasonUnconvertible = "unconvertible"
	reasonConflicting   = "conflicting"
)

type Converter struct {
	registry tooladapter.Registry
}

type Skipped struct {
	Path   string
	Reason string
}

type Rendered struct {
	Files   []tooladapter.File
	Skipped []Skipped
}

func New(registry tooladapter.Registry) Converter {
	return Converter{registry: registry}
}

func (c Converter) MachineFileToStoreEntries(client synclist.Client, machinePath string, content []byte) ([]tooladapter.Entry, error) {
	location, ok := client.Locate(machinePath)
	if !ok {
		return nil, domain.Error(ErrUnmanagedPath, "locate machine path failed", slog.String("path", machinePath))
	}
	kind := client.Roots[location.Root].Kind
	if kind == synclist.KindPlain {
		return []tooladapter.Entry{{Path: layout.PlainFile(location.Root, location.Path), Content: content}}, nil
	}
	adapter, ok := c.registry.For(string(kind))
	if !ok {
		return nil, domain.Error(ErrUnmanagedPath, "find tool adapter failed", slog.String("path", machinePath), slog.String("kind", string(kind)))
	}
	entries, err := adapter.ToKnowledge(tooladapter.File{Path: machinePath, Content: content})
	return entries, domain.WrapError(err, slog.String("path", machinePath))
}

func (c Converter) MachinePathToStorePath(client synclist.Client, machinePath string) (string, bool) {
	location, ok := client.Locate(machinePath)
	if !ok {
		return "", false
	}
	kind := client.Roots[location.Root].Kind
	if kind == synclist.KindPlain {
		return layout.PlainFile(location.Root, location.Path), true
	}
	adapter, ok := c.registry.For(string(kind))
	if !ok {
		return "", false
	}
	return adapter.ToKnowledgePath(machinePath)
}

func (c Converter) DerivedMachineFile(client synclist.Client, machinePath string) (tooladapter.File, bool) {
	location, ok := client.Locate(machinePath)
	if !ok {
		return tooladapter.File{}, false
	}
	kind := client.Roots[location.Root].Kind
	if kind == synclist.KindPlain {
		return tooladapter.File{}, false
	}
	adapter, ok := c.registry.For(string(kind))
	if !ok {
		return tooladapter.File{}, false
	}
	return adapter.DerivedFile(machinePath)
}

func (c Converter) StorePathToMachinePath(storePath string) (string, bool) {
	place := layout.Classify(storePath)
	if place.Kind == layout.KindPlain {
		return path.Join(machinelayout.PlainDir(), place.Name, place.File), true
	}
	for _, adapter := range c.registry.Adapters() {
		if machinePath, ok := adapter.FromKnowledgePath(storePath); ok {
			return machinePath, true
		}
	}
	return "", false
}

func (c Converter) StoreEntriesToMachineFiles(entries []tooladapter.Entry) Rendered {
	rendered := Rendered{Files: []tooladapter.File{}, Skipped: []Skipped{}}
	produced := []tooladapter.File{}
	indexable := []tooladapter.Entry{}
	for _, entry := range entries {
		files, err := c.storeEntryToMachineFiles(entry)
		if err != nil {
			rendered.Skipped = append(rendered.Skipped, Skipped{Path: entry.Path, Reason: reasonUnconvertible})
			continue
		}
		produced = append(produced, files...)
		if layout.Classify(entry.Path).Kind != layout.KindPlain {
			indexable = append(indexable, entry)
		}
	}
	for _, adapter := range c.registry.Adapters() {
		produced = append(produced, adapter.DerivedFiles(indexable)...)
	}
	contents := map[string][]byte{}
	for _, file := range produced {
		existing, seen := contents[file.Path]
		if !seen {
			contents[file.Path] = file.Content
			rendered.Files = append(rendered.Files, file)
			continue
		}
		if !bytes.Equal(existing, file.Content) {
			rendered.Skipped = append(rendered.Skipped, Skipped{Path: file.Path, Reason: reasonConflicting})
		}
	}
	slices.SortFunc(rendered.Files, func(a, b tooladapter.File) int {
		return strings.Compare(a.Path, b.Path)
	})
	slices.SortFunc(rendered.Skipped, func(a, b Skipped) int {
		return strings.Compare(a.Path, b.Path)
	})
	return rendered
}

func (c Converter) storeEntryToMachineFiles(entry tooladapter.Entry) ([]tooladapter.File, error) {
	if layout.Classify(entry.Path).Kind == layout.KindPlain {
		machinePath, _ := c.StorePathToMachinePath(entry.Path)
		return []tooladapter.File{{Path: machinePath, Content: entry.Content}}, nil
	}
	files := []tooladapter.File{}
	for _, adapter := range c.registry.Adapters() {
		converted, err := adapter.FromKnowledge([]tooladapter.Entry{entry})
		if err != nil {
			return nil, domain.WrapError(err, slog.String("path", entry.Path))
		}
		files = append(files, converted...)
	}
	return files, nil
}

func (c Converter) Normalize(entry tooladapter.Entry) (tooladapter.Entry, bool) {
	rendered := c.StoreEntriesToMachineFiles([]tooladapter.Entry{entry})
	if len(rendered.Skipped) > 0 {
		return tooladapter.Entry{}, false
	}
	for _, file := range rendered.Files {
		entries, err := c.MachineFileToStoreEntries(synclist.DefaultClient(), file.Path, file.Content)
		if err != nil {
			continue
		}
		for _, converted := range entries {
			if converted.Path == entry.Path {
				return converted, true
			}
		}
	}
	return tooladapter.Entry{}, false
}

func (c Converter) ReservesNoteFile(file string) bool {
	return c.registry.ReservesNoteFile(file)
}
