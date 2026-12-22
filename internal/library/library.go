package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/gitutil"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/workrepo"
)

//go:generate go tool moq -out library_mock.go . Pipeline:MockPipeline

const (
	markdownExt   = ".md"
	usageDays     = 30
	proposalLimit = 500
	storeRoot     = "."
)

type Kind string

const (
	KindInstructions Kind = "instructions"
	KindRule         Kind = "rule"
	KindSkill        Kind = "skill"
	KindSkillFile    Kind = "skill-file"
	KindAgent        Kind = "agent"
	KindOther        Kind = "other"
)

type Scope string

const (
	ScopeAlways   Scope = "always"
	ScopePaths    Scope = "paths"
	ScopeOnDemand Scope = "on-demand"
)

type Pipeline interface {
	List(ctx context.Context, params client.ListParams) ([]pipeline.Proposal, error)
	CreateChange(ctx context.Context, req client.CreateChangeRequest) (changes.Change, error)
}

type Options struct {
	WorkDir  string
	ReposDir string
	Lock     string
}

type Service struct {
	Pipeline Pipeline
	Usage    knowgraph.UsageSource
	Options  Options
}

type Entry struct {
	Path            string   `json:"path"`
	Kind            Kind     `json:"kind"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Bytes           int      `json:"bytes"`
	Lines           int      `json:"lines"`
	Scope           Scope    `json:"scope"`
	Paths           []string `json:"paths"`
	Uses            int      `json:"uses"`
	PendingProposal bool     `json:"pending_proposal"`
}

type Listing struct {
	AlwaysLoadedBytes int     `json:"always_loaded_bytes"`
	Files             []Entry `json:"files"`
}

type Document struct {
	Path     string   `json:"path"`
	Content  string   `json:"content"`
	SHA256   string   `json:"sha256"`
	Siblings []string `json:"siblings"`
}

func Hash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func (s Service) List(ctx context.Context) (Listing, error) {
	pending, err := s.pendingTargets(ctx)
	if err != nil {
		return Listing{}, err
	}
	uses := s.skillUses(ctx)
	if err := s.ensureWork(ctx); err != nil {
		return Listing{}, err
	}

	stored, err := workrepo.ListHead(ctx, s.Options.WorkDir, storeRoot)
	if err != nil {
		return Listing{}, err
	}
	paths := slices.DeleteFunc(stored, func(p string) bool { return !isLibraryFile(p) })
	slices.Sort(paths)

	listing := Listing{Files: make([]Entry, 0, len(paths))}
	for _, p := range paths {
		content, err := workrepo.ReadHead(ctx, s.Options.WorkDir, p)
		if err != nil {
			return Listing{}, err
		}
		entry := describe(p, string(content))
		entry.Uses = uses[p]
		entry.PendingProposal = pending[p]
		if entry.Scope == ScopeAlways {
			listing.AlwaysLoadedBytes += entry.Bytes
		}
		listing.Files = append(listing.Files, entry)
	}
	return listing, nil
}

func (s Service) Read(ctx context.Context, p string) (Document, error) {
	if err := pipeline.ValidateTarget(p); err != nil {
		return Document{}, err
	}
	if err := s.ensureWork(ctx); err != nil {
		return Document{}, err
	}
	content, err := workrepo.ReadHead(ctx, s.Options.WorkDir, p)
	if err != nil {
		return Document{}, err
	}
	siblings := []string{}
	if name, inSkill := layout.SkillName(p); inSkill {
		stored, err := workrepo.ListHead(ctx, s.Options.WorkDir, layout.SkillDir(name))
		if err != nil {
			return Document{}, err
		}
		for _, other := range stored {
			if other != p {
				siblings = append(siblings, other)
			}
		}
		slices.Sort(siblings)
	}
	return Document{Path: p, Content: string(content), SHA256: Hash(content), Siblings: siblings}, nil
}

func (s Service) ensureWork(ctx context.Context) error {
	cloned, err := workrepo.HasClone(s.Options.WorkDir)
	if err != nil {
		return err
	}
	if cloned {
		return nil
	}
	return gitutil.WithFileLock(s.Options.Lock, func() error {
		return workrepo.EnsureWork(ctx, s.Options.ReposDir, s.Options.WorkDir)
	})
}

func (s Service) pendingTargets(ctx context.Context) (map[string]bool, error) {
	targets := map[string]bool{}
	for _, status := range []pipeline.Status{pipeline.StatusPending, pipeline.StatusApproved} {
		found, err := s.Pipeline.List(ctx, client.ListParams{Status: &status, Limit: proposalLimit})
		if err != nil {
			return nil, err
		}
		for _, proposal := range found {
			for _, file := range proposal.Files {
				targets[file.TargetPath] = true
			}
		}
	}
	return targets, nil
}

func (s Service) skillUses(ctx context.Context) map[string]int {
	uses := map[string]int{}
	if s.Usage == nil {
		return uses
	}
	totals, err := s.Usage.Load(ctx, time.Now(), usageDays)
	if err != nil {
		domain.LogWarn(ctx, "library usage unavailable", err)
		return uses
	}
	for p, used := range totals.Paths {
		uses[p] = used.Uses
	}
	return uses
}

func describe(p, content string) Entry {
	kind := kindOf(p)
	entry := Entry{Path: p, Kind: kind, Bytes: len(content), Lines: countLines(content), Paths: []string{}}

	doc := frontmatter.Document{Body: content}
	if strings.HasSuffix(p, markdownExt) {
		parsed, err := frontmatter.Parse([]byte(content))
		if err == nil {
			doc = parsed
		}
	}
	entry.Description = doc.Summary()
	entry.Name = nameOf(p, kind, doc)
	entry.Scope = ScopeOnDemand

	switch {
	case kind == KindInstructions:
		entry.Scope = ScopeAlways
	case kind == KindRule && hasPaths(doc.AppliesTo):
		entry.Scope = ScopePaths
		entry.Paths = doc.AppliesTo
	case kind == KindRule:
		entry.Scope = ScopeAlways
	}
	return entry
}

func isLibraryFile(p string) bool {
	kinds := []layout.Kind{layout.KindInstructions, layout.KindRule, layout.KindSkill, layout.KindSkillFile, layout.KindAgent}
	return slices.Contains(kinds, layout.Classify(p).Kind)
}

func kindOf(p string) Kind {
	_, inSkill := layout.SkillName(p)
	switch {
	case p == layout.Instructions():
		return KindInstructions
	case layout.Within(p, layout.RulesDir()) && strings.HasSuffix(p, markdownExt):
		return KindRule
	case layout.Classify(p).Kind == layout.KindSkill:
		return KindSkill
	case inSkill:
		return KindSkillFile
	case layout.Within(p, layout.AgentsDir()):
		return KindAgent
	default:
		return KindOther
	}
}

func nameOf(p string, kind Kind, doc frontmatter.Document) string {
	switch {
	case doc.Name != "":
		return doc.Name
	case kind == KindSkill:
		return path.Base(path.Dir(p))
	default:
		return strings.TrimSuffix(path.Base(p), path.Ext(p))
	}
}

func hasPaths(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { return strings.TrimSpace(p) != "" })
}

func countLines(content string) int {
	if content == "" {
		return 0
	}
	lines := strings.Count(content, "\n")
	if !strings.HasSuffix(content, "\n") {
		lines++
	}
	return lines
}
