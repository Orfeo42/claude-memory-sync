package syncapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"claude-memory-sync/internal/gitserver"
	"claude-memory-sync/internal/machines"
	"claude-memory-sync/internal/syncwire"
)

func (h *Handler) files(ctx context.Context, w http.ResponseWriter, r *http.Request, machine machines.Machine) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, syncwire.MaxRequestSize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req syncwire.FilesRequest
	if err := decoder.Decode(&req); err != nil {
		return nil, decodeError(err)
	}

	if err := req.Validate(); err != nil {
		return nil, validationRejection(err)
	}

	dir := gitserver.CanonicalDir(h.reposRoot)
	if revision(ctx, dir, req.Version+"^{commit}") == "" {
		return nil, reject(http.StatusUnprocessableEntity, syncwire.CodeUnknownVersion, nil)
	}

	rendered, err := h.render(ctx, req.Version)
	if err != nil {
		return nil, err
	}

	available, err := h.servableFiles(ctx, machine, rendered)
	if err != nil {
		return nil, err
	}

	var missing []string
	resp := syncwire.FilesResponse{Files: make([]syncwire.File, 0, len(req.Paths))}
	for _, path := range req.Paths {
		file, found := available[path]
		if !found {
			missing = append(missing, path)
			continue
		}

		resp.Files = append(resp.Files, syncwire.File{Path: path, SHA256: file.sha256, Content: &file.content})
	}

	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, reject(http.StatusUnprocessableEntity, syncwire.CodeInvalidPath, missing)
	}

	return json.Marshal(resp.Normalize())
}
