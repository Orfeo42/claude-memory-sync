package syncapi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	mainRef      = "refs/heads/main"
	emptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

	modeFile       = "100644"
	modeExecutable = "100755"
	modeTree       = "040000"
	nulSeparator   = "\x00"

	committerName   = "memory-agent"
	committerDomain = "@memory-agent.local"
)

type treeNode struct {
	blob     string
	children map[string]*treeNode
}

func revision(ctx context.Context, dir, rev string) string {
	out, err := gitutil.RunOutput(ctx, dir, "rev-parse", "--verify", "--quiet", rev)
	if err != nil {
		return ""
	}

	return out
}

func listTree(ctx context.Context, dir, commit string) (map[string]string, error) {
	out, err := gitutil.RunOutput(ctx, dir, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return nil, domain.Error(err, "failed to list tree", slog.String("commit", commit))
	}

	blobs := map[string]string{}
	for _, record := range strings.Split(out, nulSeparator) {
		meta, path, found := strings.Cut(record, "\t")
		if !found {
			continue
		}

		fields := strings.Fields(meta)
		if len(fields) != 3 || (fields[0] != modeFile && fields[0] != modeExecutable) {
			continue
		}

		blobs[path] = fields[2]
	}

	return blobs, nil
}

func readBlob(ctx context.Context, dir, sha string) ([]byte, error) {
	content, err := gitutil.RunInput(ctx, dir, nil, "cat-file", "blob", sha)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("blob", sha))
	}

	return content, nil
}

func writeBlob(ctx context.Context, dir string, content []byte) (string, error) {
	out, err := gitutil.RunInput(ctx, dir, content, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", domain.WrapError(err)
	}

	return strings.TrimSpace(string(out)), nil
}

func changedPaths(ctx context.Context, dir, from, to string) ([]string, error) {
	out, err := gitutil.RunOutput(ctx, dir, "diff", "--name-only", "--no-renames", "-z", from, to)
	if err != nil {
		return nil, domain.Error(err, "failed to diff trees", slog.String("from", from), slog.String("to", to))
	}

	paths := []string{}
	for _, path := range strings.Split(out, nulSeparator) {
		if path != "" {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)

	return paths, nil
}

func (n *treeNode) insert(path, blob string) bool {
	segments := strings.Split(path, "/")
	node := n
	for _, segment := range segments[:len(segments)-1] {
		child, exists := node.children[segment]
		if !exists {
			child = &treeNode{children: map[string]*treeNode{}}
			node.children[segment] = child
		}
		if child.blob != "" {
			return false
		}
		node = child
	}

	name := segments[len(segments)-1]
	if _, exists := node.children[name]; exists {
		return false
	}
	node.children[name] = &treeNode{blob: blob}

	return true
}

func writeTree(ctx context.Context, dir string, node *treeNode) (string, error) {
	var records strings.Builder
	for name, child := range node.children {
		if child.blob != "" {
			fmt.Fprintf(&records, "%s blob %s\t%s%s", modeFile, child.blob, name, nulSeparator)
			continue
		}

		sha, err := writeTree(ctx, dir, child)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&records, "%s tree %s\t%s%s", modeTree, sha, name, nulSeparator)
	}

	out, err := gitutil.RunInput(ctx, dir, []byte(records.String()), "mktree", "-z")
	if err != nil {
		return "", domain.WrapError(err)
	}

	return strings.TrimSpace(string(out)), nil
}

func commitTree(ctx context.Context, dir, name, tree, parent, message string) (string, error) {
	args := []string{
		"-c", "user.name=" + committerName,
		"-c", "user.email=" + name + committerDomain,
		"-c", "commit.gpgsign=false",
		"commit-tree", tree, "-m", message,
	}
	if parent != "" {
		args = append(args, "-p", parent)
	}

	commit, err := gitutil.RunOutput(ctx, dir, args...)
	if err != nil {
		return "", domain.Error(err, "failed to create commit")
	}

	if err := gitutil.Run(ctx, dir, "update-ref", mainRef, commit); err != nil {
		return "", domain.Error(err, "failed to update main ref")
	}

	return commit, nil
}
