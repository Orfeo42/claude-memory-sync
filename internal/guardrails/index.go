package guardrails

import (
	"fmt"
	"os"
	"path/filepath"

	"claude-memory-sync/internal/layout"
)

const IndexStub = "# Memory index\n"

func WriteIndexStub(memoryDir string) error {
	indexPath := filepath.Join(memoryDir, layout.NotesIndexName())

	content, err := os.ReadFile(indexPath)
	if err == nil && string(content) == IndexStub {
		return nil
	}

	if err := os.WriteFile(indexPath, []byte(IndexStub), 0o600); err != nil {
		return fmt.Errorf("write memory index: %w", err)
	}

	return nil
}
