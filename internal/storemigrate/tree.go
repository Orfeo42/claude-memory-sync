package storemigrate

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	committerName  = "memory-synthesizer"
	committerEmail = "memory-synthesizer@local"
	fileMode       = "100644"
	treeMode       = "040000"
	nulSeparator   = "\x00"
)

type treeNode struct {
	blobs map[string]string
	dirs  map[string]*treeNode
}

func newTreeNode() *treeNode {
	return &treeNode{blobs: map[string]string{}, dirs: map[string]*treeNode{}}
}

func (n *treeNode) add(segments []string, blob string) {
	if len(segments) == 1 {
		n.blobs[segments[0]] = blob
		return
	}
	child, found := n.dirs[segments[0]]
	if !found {
		child = newTreeNode()
		n.dirs[segments[0]] = child
	}
	child.add(segments[1:], blob)
}

func readTree(ctx context.Context, repoDir, rev string) (map[string][]byte, error) {
	out, err := gitutil.RunInput(ctx, repoDir, nil, "ls-tree", "-r", "-z", "--name-only", rev)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("rev", rev))
	}
	files := map[string][]byte{}
	for name := range bytes.SplitSeq(out, []byte(nulSeparator)) {
		if len(name) == 0 {
			continue
		}
		content, err := gitutil.RunInput(ctx, repoDir, nil, "cat-file", "blob", rev+":"+string(name))
		if err != nil {
			return nil, domain.WrapError(err, slog.String("rev", rev), slog.String("path", string(name)))
		}
		files[string(name)] = content
	}
	return files, nil
}

func writeTree(ctx context.Context, repoDir string, node *treeNode) (string, error) {
	var records strings.Builder
	for _, name := range slices.Sorted(maps.Keys(node.blobs)) {
		fmt.Fprintf(&records, "%s blob %s\t%s%s", fileMode, node.blobs[name], name, nulSeparator)
	}
	for _, name := range slices.Sorted(maps.Keys(node.dirs)) {
		sha, err := writeTree(ctx, repoDir, node.dirs[name])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&records, "%s tree %s\t%s%s", treeMode, sha, name, nulSeparator)
	}
	out, err := gitutil.RunInput(ctx, repoDir, []byte(records.String()), "mktree", "-z")
	if err != nil {
		return "", domain.WrapError(err)
	}
	return strings.TrimSpace(string(out)), nil
}

func commitParentless(ctx context.Context, repoDir string, files map[string][]byte, message string) (string, error) {
	root := newTreeNode()
	for p, content := range files {
		out, err := gitutil.RunInput(ctx, repoDir, content, "hash-object", "-w", "--stdin")
		if err != nil {
			return "", domain.WrapError(err, slog.String("path", p))
		}
		root.add(strings.Split(p, pathSeparator), strings.TrimSpace(string(out)))
	}
	tree, err := writeTree(ctx, repoDir, root)
	if err != nil {
		return "", err
	}
	commit, err := gitutil.RunOutput(ctx, repoDir,
		"-c", "user.name="+committerName,
		"-c", "user.email="+committerEmail,
		"-c", "commit.gpgsign=false",
		"commit-tree", tree, "-m", message,
	)
	if err != nil {
		return "", domain.Error(err, "create marker commit failed")
	}
	return commit, nil
}

func readRef(ctx context.Context, repoDir, ref string) (string, error) {
	sha, err := gitutil.RunOutput(ctx, repoDir, "for-each-ref", "--format=%(objectname)", ref)
	if err != nil {
		return "", domain.Error(err, "read ref failed", slog.String("ref", ref))
	}
	return sha, nil
}
