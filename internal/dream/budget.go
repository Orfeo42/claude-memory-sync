package dream

import (
	"bytes"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/domain"
)

const IndexMaxLines = 150

type IndexBudget struct {
	Lines int  `json:"lines"`
	Bytes int  `json:"bytes"`
	Over  bool `json:"over"`
}

func ArchiveCap(entries, percent int) int {
	return max(1, entries*percent/100)
}

func CheckIndex(memoryDir string, maxBytes int) (IndexBudget, error) {
	data, err := os.ReadFile(filepath.Join(memoryDir, indexFile))
	if os.IsNotExist(err) {
		return IndexBudget{}, nil
	}
	if err != nil {
		return IndexBudget{}, domain.Error(err, "read memory index failed")
	}

	lines := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	return IndexBudget{
		Lines: lines,
		Bytes: len(data),
		Over:  lines > IndexMaxLines || len(data) > maxBytes,
	}, nil
}
