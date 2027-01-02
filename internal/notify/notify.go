package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"claude-memory-sync/internal/domain"
)

const sendTimeout = 10 * time.Second

type Event struct {
	Event       string         `json:"event"`
	Flow        string         `json:"flow"`
	RunID       string         `json:"run_id"`
	Status      string         `json:"status"`
	Error       *string        `json:"error,omitempty"`
	Summary     map[string]int `json:"summary"`
	ReportPath  string         `json:"report_path"`
	Proposals   []Proposal     `json:"proposals,omitempty"`
	Suggestions []Suggestion   `json:"suggestions,omitempty"`
}

type Suggestion struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Proposal struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Sender struct {
	httpClient *http.Client
}

func NewSender() *Sender {
	return &Sender{httpClient: &http.Client{
		Timeout: sendTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func ValidateURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return domain.Error(domain.ErrValidation, "notification url must be an absolute http or https url")
	}
	return nil
}

func (s *Sender) Send(ctx context.Context, target string, ev Event) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return domain.Error(err, "encode notification failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return domain.Error(domain.ErrValidation, "build notification request failed")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return domain.Error(domain.ErrUpstream, "notification endpoint unreachable")
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return domain.Error(domain.ErrUpstream, "read notification response failed")
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return domain.Error(domain.ErrUpstream, "notification endpoint rejected the event", slog.Int("status_code", resp.StatusCode))
	}
	return nil
}
