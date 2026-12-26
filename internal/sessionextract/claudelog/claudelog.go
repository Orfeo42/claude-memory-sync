package claudelog

import (
	"io"

	"claude-memory-sync/internal/sessionextract"
)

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

func (r Reader) Logs(_ string) ([]sessionextract.Log, error) {
	return nil, nil
}

func (r Reader) Read(_ io.Reader, _ sessionextract.Sink) error {
	return nil
}
