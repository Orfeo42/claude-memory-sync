package claudelog

import "claude-memory-sync/internal/sessionextract"

const Tool = "claude"

type Reader struct {
	slugPrefix string
}

func New(slugPrefix string) Reader {
	return Reader{slugPrefix: slugPrefix}
}

func (r Reader) Tool() string {
	return Tool
}

var _ sessionextract.Reader = Reader{}
