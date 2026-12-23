package workrepo

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/gitutil"
)

const (
	ShowMaxBytes  = 200000
	showTruncated = "\n… diff truncated\n"
)

func ListHead(ctx context.Context, workDir, prefix string) ([]string, error) {
	filled, err := gitutil.HasCommit(ctx, workDir, "HEAD")
	if err != nil {
		return nil, err
	}
	if !filled {
		return nil, nil
	}

	out, err := gitutil.RunInput(ctx, workDir, nil, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", prefix)
	if err != nil {
		return nil, domain.WrapError(err, slog.String("prefix", prefix))
	}

	var paths []string
	for name := range bytes.SplitSeq(out, []byte{0}) {
		if len(name) > 0 {
			paths = append(paths, string(name))
		}
	}
	return paths, nil
}

func ReadHead(ctx context.Context, workDir, path string) ([]byte, error) {
	out, err := gitutil.RunInput(ctx, workDir, nil, "cat-file", "blob", "HEAD:"+path)
	if err != nil {
		return nil, domain.Error(domain.ErrNotFound, "file not found at HEAD", slog.String("path", path), slog.String("cause", err.Error()))
	}
	return out, nil
}

func ShowPaths(ctx context.Context, workDir, sha string, paths []string) (string, error) {
	args := append([]string{"show", "--format=", sha, "--"}, paths...)
	out, err := gitutil.RunInput(ctx, workDir, nil, args...)
	if err != nil {
		return "", domain.WrapError(err, slog.String("sha", sha))
	}
	if len(out) <= ShowMaxBytes {
		return string(out), nil
	}

	cut := ShowMaxBytes
	for cut > 0 && !utf8.RuneStart(out[cut]) {
		cut--
	}
	return strings.TrimRight(string(out[:cut]), "\n") + showTruncated, nil
}
