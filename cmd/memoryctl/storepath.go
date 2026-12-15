package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/layout"
)

const (
	storeKindInstructions = "instructions"
	storeKindRule         = "rule"
	storeKindSkill        = "skill"
	storeKindAgent        = "agent"
	storeKindNote         = "note"
	storeKindNotesDir     = "notes-dir"
	storeKindProjectDir   = "project-dir"
	storeKindTopic        = "topic"
	storeKindPlain        = "plain"

	flagProject = "project"
	flagName    = "name"
	flagFile    = "file"
	flagRoot    = "root"
)

type storePathFlags struct {
	kind    string
	project string
	name    string
	file    string
	root    string
}

func requiredStorePathFlags() map[string][]string {
	return map[string][]string{
		storeKindInstructions: {},
		storeKindRule:         {flagFile},
		storeKindSkill:        {flagName},
		storeKindAgent:        {flagFile},
		storeKindNote:         {flagProject, flagFile},
		storeKindNotesDir:     {flagProject},
		storeKindProjectDir:   {flagProject},
		storeKindTopic:        {flagName},
		storeKindPlain:        {flagRoot, flagFile},
	}
}

func cmdStorePath(_ context.Context, args []string) error {
	fs := flag.NewFlagSet("store-path", flag.ExitOnError)
	var given storePathFlags
	fs.StringVar(&given.kind, "kind", "", "store path kind")
	fs.StringVar(&given.project, flagProject, "", "project key")
	fs.StringVar(&given.name, flagName, "", "skill name or topic slug")
	fs.StringVar(&given.file, flagFile, "", "file name")
	fs.StringVar(&given.root, flagRoot, "", "plain root name")
	if err := fs.Parse(args); err != nil {
		return domain.Error(err, "parse store-path flags failed")
	}

	required, known := requiredStorePathFlags()[given.kind]
	if !known {
		return domain.Error(domain.ErrValidation, "kind flag must be a known store path kind")
	}
	for _, flagKey := range required {
		if given.values()[flagKey] == "" {
			return domain.Error(domain.ErrValidation, "flag required by kind is missing", slog.String("flag", flagKey))
		}
	}

	if _, err := fmt.Fprintln(os.Stdout, given.storePath()); err != nil {
		return domain.Error(err, "write store path failed")
	}
	return nil
}

func (f storePathFlags) values() map[string]string {
	return map[string]string{flagProject: f.project, flagName: f.name, flagFile: f.file, flagRoot: f.root}
}

func (f storePathFlags) storePath() string {
	switch f.kind {
	case storeKindRule:
		return layout.Rule(f.file)
	case storeKindSkill:
		return layout.Skill(f.name)
	case storeKindAgent:
		return layout.Agent(f.file)
	case storeKindNote:
		return layout.Note(f.project, f.file)
	case storeKindNotesDir:
		return layout.NotesDir(f.project)
	case storeKindProjectDir:
		return layout.ProjectDir(f.project)
	case storeKindTopic:
		return layout.Topic(f.name)
	case storeKindPlain:
		return layout.PlainFile(f.root, f.file)
	}
	return layout.Instructions()
}
