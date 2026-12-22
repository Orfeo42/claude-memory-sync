package client

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
)

type CreateChangeRequest struct {
	RunID     string       `json:"run_id"`
	Flow      string       `json:"flow"`
	Kind      changes.Kind `json:"kind"`
	Reason    string       `json:"reason"`
	Summary   string       `json:"summary"`
	Paths     []string     `json:"paths"`
	CommitSHA string       `json:"commit_sha"`
}

type ListChangesParams struct {
	RunID  string
	Flow   string
	Undone *bool
	Before *time.Time
	Limit  int
}

type markChangeUndoneRequest struct {
	UndoSHA string `json:"undo_sha"`
}

type listChangesResponse struct {
	Changes []changes.Change `json:"changes"`
}

func changePath(id, suffix string) string {
	return "/v1/changes/" + url.PathEscape(id) + suffix
}

func (c *Client) CreateChange(ctx context.Context, req CreateChangeRequest) (changes.Change, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return changes.Change{}, domain.Error(err, "encode create change request failed")
	}
	return c.changeCall(ctx, "create_change", http.MethodPost, "/v1/changes", body)
}

func (c *Client) ListChanges(ctx context.Context, params ListChangesParams) ([]changes.Change, error) {
	query := url.Values{}
	if params.RunID != "" {
		query.Set("run_id", params.RunID)
	}
	if params.Flow != "" {
		query.Set("flow", params.Flow)
	}
	if params.Undone != nil {
		query.Set("undone", strconv.FormatBool(*params.Undone))
	}
	if params.Before != nil {
		query.Set("before", params.Before.Format(time.RFC3339Nano))
	}
	if params.Limit > 0 {
		query.Set("limit", strconv.Itoa(params.Limit))
	}

	data, _, err := c.do(ctx, "list_changes", http.MethodGet, "/v1/changes?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}

	var resp listChangesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, domain.Error(err, "decode list changes response failed", slog.String("operation", "list_changes"))
	}
	if resp.Changes == nil {
		return []changes.Change{}, nil
	}
	return resp.Changes, nil
}

func (c *Client) GetChange(ctx context.Context, id string) (changes.Change, error) {
	return c.changeCall(ctx, "get_change", http.MethodGet, changePath(id, ""), nil)
}

func (c *Client) MarkChangeUndone(ctx context.Context, id, undoSHA string) (changes.Change, error) {
	body, err := json.Marshal(markChangeUndoneRequest{UndoSHA: undoSHA})
	if err != nil {
		return changes.Change{}, domain.Error(err, "encode mark change undone request failed")
	}
	return c.changeCall(ctx, "mark_change_undone", http.MethodPost, changePath(id, "/undone"), body)
}

func (c *Client) changeCall(ctx context.Context, operation, method, path string, body []byte) (changes.Change, error) {
	data, _, err := c.do(ctx, operation, method, path, body)
	if err != nil {
		return changes.Change{}, err
	}

	var change changes.Change
	if err := json.Unmarshal(data, &change); err != nil {
		return changes.Change{}, domain.Error(err, "decode change response failed", slog.String("operation", operation))
	}
	return change, nil
}
