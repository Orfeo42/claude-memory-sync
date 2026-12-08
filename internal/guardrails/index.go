package guardrails

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	IndexStub           = "# Memory index\n"
	memoryIndexFilename = "MEMORY.md"
)

func WriteIndexStub(memoryDir string) error {
	indexPath := filepath.Join(memoryDir, memoryIndexFilename)

	content, err := os.ReadFile(indexPath)
	if err == nil && string(content) == IndexStub {
		return nil
	}

	if err := os.WriteFile(indexPath, []byte(IndexStub), 0o600); err != nil {
		return fmt.Errorf("write memory index: %w", err)
	}

	return nil
}
