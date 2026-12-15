package intake

import (
	"claude-memory-sync/internal/machinestore"
	"claude-memory-sync/internal/tooladapter/supported"
)

const (
	claudeAndToolConfig = "roots:\n  claude:\n    path: ~/.claude\n    kind: claude\n  tool:\n    path: ~/tool\n    kind: plain\n"
	toolOnlyConfig      = "roots:\n  tool:\n    path: ~/tool\n    kind: plain\n"
)

func newConverter() machinestore.Converter {
	return machinestore.New(supported.Registry())
}
