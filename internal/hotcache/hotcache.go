package hotcache

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/guardrails"
)

const (
	hotBeginMarker = "<!-- HOT:BEGIN -->"
	hotEndMarker   = "<!-- HOT:END -->"
)

const memoryIndexFile = "MEMORY.md"

const (
	reasonEmptyDigest    = "empty digest"
	reasonDigestTooLarge = "digest too large"
)

type Result struct {
	Written bool   `json:"written"`
	Reason  string `json:"reason"`
}

func Write(memoryDir string, maxBytes int, in io.Reader) (Result, error) {
	digest, err := io.ReadAll(in)
	if err != nil {
		return Result{}, domain.Error(err, "read digest input failed")
	}

	if strings.TrimSpace(string(digest)) == "" {
		return Result{Written: false, Reason: reasonEmptyDigest}, nil
	}

	err = guardrails.ReplaceHotBlock(memoryDir, digest, maxBytes)
	if errors.Is(err, guardrails.ErrDigestTooLarge) {
		return Result{Written: false, Reason: reasonDigestTooLarge}, nil
	}
	if err != nil {
		return Result{}, domain.Error(err, "replace hot block failed")
	}

	return Result{Written: true, Reason: ""}, nil
}

func findHotBlock(lines []string) (int, int) {
	beginIdx, endIdx := -1, -1
	for i, line := range lines {
		if line == hotBeginMarker {
			beginIdx = i
		}
		if line == hotEndMarker {
			endIdx = i
		}
	}
	if beginIdx == -1 || endIdx == -1 || endIdx <= beginIdx {
		return -1, -1
	}
	return beginIdx, endIdx
}

func ExtractDigest(content string) string {
	lines := strings.Split(content, "\n")
	beginIdx, endIdx := findHotBlock(lines)
	if beginIdx == -1 {
		return ""
	}
	return strings.Join(lines[beginIdx+1:endIdx], "\n")
}

func Remove(memoryDir string) (bool, error) {
	root, err := os.OpenRoot(memoryDir)
	if err != nil {
		return false, domain.Error(err, "open memory dir failed")
	}
	defer root.Close()

	content, err := root.ReadFile(memoryIndexFile)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, domain.Error(err, "read memory index failed")
	}

	lines := strings.Split(string(content), "\n")
	beginIdx, endIdx := findHotBlock(lines)
	if beginIdx == -1 {
		return false, nil
	}

	if endIdx+1 < len(lines) && lines[endIdx+1] == "" {
		endIdx++
	}
	kept := slices.Concat(lines[:beginIdx], lines[endIdx+1:])

	if err := root.WriteFile(memoryIndexFile, []byte(strings.Join(kept, "\n")), 0o600); err != nil {
		return false, domain.Error(err, "write memory index failed")
	}

	return true, nil
}
