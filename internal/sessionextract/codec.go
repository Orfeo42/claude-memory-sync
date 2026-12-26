package sessionextract

import (
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"

	"claude-memory-sync/internal/domain"
)

func WriteEntries(w io.Writer, entries []Entry) error {
	encoder := json.NewEncoder(w)
	for _, entry := range entries {
		if err := encoder.Encode(entry); err != nil {
			return domain.Error(domain.ErrInternal, "encode session entry failed", slog.String("cause", err.Error()))
		}
	}
	return nil
}

func ReadEntries(r io.Reader) iter.Seq2[Entry, error] {
	return func(yield func(Entry, error) bool) {
		decoder := json.NewDecoder(r)
		for {
			var entry Entry
			err := decoder.Decode(&entry)
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(Entry{}, domain.Error(domain.ErrValidation, "decode session entry failed", slog.String("cause", err.Error())))
				return
			}
			if !yield(entry, nil) {
				return
			}
		}
	}
}
