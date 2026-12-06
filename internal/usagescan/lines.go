package usagescan

import (
	"bufio"
	"errors"
	"io"
)

const (
	maxLineBytes    = 32 << 20
	readBufferBytes = 64 << 10
)

type lineReader struct {
	reader   *bufio.Reader
	line     []byte
	consumed int64
	oversize bool
}

func newLineReader(r io.Reader) *lineReader {
	return &lineReader{reader: bufio.NewReaderSize(r, readBufferBytes)}
}

func (l *lineReader) next() error {
	l.line = l.line[:0]
	l.consumed = 0
	l.oversize = false

	for {
		chunk, err := l.reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
		l.consumed += int64(len(chunk))
		l.keep(chunk)
		if err == nil {
			return nil
		}
	}
}

func (l *lineReader) keep(chunk []byte) {
	if l.oversize {
		return
	}
	if len(l.line)+len(chunk) > maxLineBytes {
		l.oversize = true
		l.line = l.line[:0]
		return
	}
	l.line = append(l.line, chunk...)
}
