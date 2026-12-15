package supported

import (
	"claude-memory-sync/internal/tooladapter"
	"claude-memory-sync/internal/tooladapter/claude"
)

func Registry() tooladapter.Registry {
	return tooladapter.NewRegistry(claude.New())
}
