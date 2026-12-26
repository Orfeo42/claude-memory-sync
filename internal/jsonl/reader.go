package jsonl

import (
	"bufio"
	"errors"
	"io"
)

const (
	MaxLineBytes    = 32 << 20
	readBufferBytes = 64 << 10
)

type Reader struct {
	reader   *bufio.Reader
	line     []byte
	consumed int64
	oversize bool
}

func NewReader(r io.Reader) *Reader {
	return &Reader{reader: bufio.NewReaderSize(r, readBufferBytes)}
}

func (l *Reader) Next() error {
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

func (l *Reader) Line() []byte {
	return l.line
}

func (l *Reader) Consumed() int64 {
	return l.consumed
}

func (l *Reader) Oversize() bool {
	return l.oversize
}

func (l *Reader) keep(chunk []byte) {
	if l.oversize {
		return
	}
	if len(l.line)+len(chunk) > MaxLineBytes {
		l.oversize = true
		l.line = l.line[:0]
		return
	}
	l.line = append(l.line, chunk...)
}
