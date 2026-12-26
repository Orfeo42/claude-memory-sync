package syncwire

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"

	"claude-memory-sync/internal/domain"
)

const (
	PathExtractBatch = PathExtracts + "/batch"

	MaxExtractBatchSize  = 16 << 20
	MaxExtractBatchParts = 4096

	maxExtractHeaderBytes = 4 << 10
)

type ExtractHeader struct {
	Tool    string `json:"tool"`
	Project string `json:"project"`
	Session string `json:"session"`
	Log     string `json:"log"`
	Dropped int    `json:"dropped"`
	From    int64  `json:"from"`
	To      int64  `json:"to"`
	Size    int64  `json:"size"`
}

type ExtractPart struct {
	Header ExtractHeader
	Offset int64
}

type ExtractStatus string

const (
	ExtractStored   ExtractStatus = "stored"
	ExtractIgnored  ExtractStatus = "ignored"
	ExtractMoved    ExtractStatus = "moved"
	ExtractRejected ExtractStatus = "rejected"
	ExtractFailed   ExtractStatus = "failed"
)

type ExtractResult struct {
	Index   int           `json:"index"`
	Status  ExtractStatus `json:"status"`
	Entries int           `json:"entries"`
	Dropped int           `json:"dropped"`
}

func WriteExtract(w io.Writer, header ExtractHeader, content []byte) error {
	header.Size = int64(len(content))
	if err := json.NewEncoder(w).Encode(header); err != nil {
		return domain.Error(domain.ErrInternal, "write extract header failed", slog.String("cause", err.Error()))
	}
	if _, err := w.Write(content); err != nil {
		return domain.Error(domain.ErrInternal, "write extract content failed", slog.String("cause", err.Error()))
	}
	return nil
}

func ExtractParts(body io.ReaderAt, size int64) ([]ExtractPart, error) {
	parts := []ExtractPart{}
	for offset := int64(0); offset < size; {
		if len(parts) == MaxExtractBatchParts {
			return nil, domain.Error(domain.ErrValidation, "extract batch has too many parts", slog.Int("limit", MaxExtractBatchParts))
		}
		reader := bufio.NewReaderSize(io.NewSectionReader(body, offset, size-offset), maxExtractHeaderBytes)
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
			return nil, domain.Error(domain.ErrValidation, "extract header is incomplete", slog.Int64("offset", offset))
		}
		if err != nil {
			return nil, domain.Error(domain.ErrInternal, "read extract header failed", slog.String("cause", err.Error()))
		}
		var header ExtractHeader
		if err := json.Unmarshal(line, &header); err != nil {
			return nil, domain.Error(domain.ErrValidation, "extract header is unreadable", slog.Int64("offset", offset))
		}
		content := offset + int64(len(line))
		if header.Size < 0 || header.Size > size-content {
			return nil, domain.Error(domain.ErrValidation, "extract content is incomplete", slog.Int64("offset", offset))
		}
		parts = append(parts, ExtractPart{Header: header, Offset: content})
		offset = content + header.Size
	}
	return parts, nil
}
