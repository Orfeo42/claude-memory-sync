package readers

import (
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/sessionextract/claudelog"
)

func For(tool, slugPrefix string) (sessionextract.Reader, bool) {
	if tool == claudelog.Tool {
		return claudelog.New(slugPrefix), true
	}
	return nil, false
}
