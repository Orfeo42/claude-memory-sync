package syncer

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"claude-memory-sync/internal/deletions"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/machinelayout"
	"claude-memory-sync/internal/manifest"
	"claude-memory-sync/internal/synclist"
	"claude-memory-sync/internal/syncwire"
)

const gitDirName = ".git"

func mappedToMachine(path string) bool {
	if path == synclist.FileName || path == deletions.FileName {
		return false
	}
	return path != gitDirName && !strings.HasPrefix(path, gitDirName+"/") && !machinelayout.Within(path, machinelayout.TopicsDir())
}

func canonicalManifest(remote syncwire.ManifestResponse) manifest.Manifest {
	m := manifest.Manifest{}
	for _, entry := range remote.Files {
		if mappedToMachine(entry.Path) {
			m = append(m, manifest.Entry{Path: entry.Path, SHA256: entry.SHA256, Size: entry.Size})
		}
	}
	return m
}

func (a *Agent) download(ctx context.Context, remote syncwire.ManifestResponse, paths []string) (map[string][]byte, error) {
	contents := make(map[string][]byte, len(paths))
	if len(paths) == 0 {
		return contents, nil
	}

	hashes := make(map[string]string, len(remote.Files))
	for _, entry := range remote.Files {
		hashes[entry.Path] = entry.SHA256
	}
	for chunk := range slices.Chunk(slices.Sorted(slices.Values(paths)), syncwire.MaxFilesPerGet) {
		resp, err := a.api.files(ctx, syncwire.FilesRequest{Version: remote.Version, Paths: chunk})
		if err != nil {
			return nil, domain.Error(err, "download files")
		}
		if err := verifyChunk(resp, chunk, hashes, contents); err != nil {
			return nil, err
		}
	}
	return contents, nil
}

func verifyChunk(resp syncwire.FilesResponse, chunk []string, hashes map[string]string, contents map[string][]byte) error {
	for _, file := range resp.Files {
		if !slices.Contains(chunk, file.Path) {
			return domain.Error(domain.ErrUpstream, "memory server returned an unrequested file", slog.String("path", file.Path))
		}
		if file.Content == nil || syncwire.Sum(*file.Content) != hashes[file.Path] {
			return domain.Error(domain.ErrUpstream, "downloaded file does not match its hash", slog.String("path", file.Path))
		}
		contents[file.Path] = *file.Content
	}
	for _, path := range chunk {
		if _, ok := contents[path]; !ok {
			return domain.Error(domain.ErrUpstream, "memory server did not return a requested file", slog.String("path", path))
		}
	}
	return nil
}
