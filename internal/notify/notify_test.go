package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

func sampleEvent() Event {
	msg := "boom"
	return Event{
		Event:      "run_finished",
		Flow:       "intake",
		RunID:      "run-1",
		Status:     "failed",
		Error:      &msg,
		Summary:    map[string]int{"projects": 2},
		ReportPath: "#/runs/run-1",
	}
}

func TestSenderSend(t *testing.T) {
	t.Run("suggestions are sent with kind, name and reason", func(t *testing.T) {
		var body []byte
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
		}))
		defer srv.Close()

		ev := sampleEvent()
		ev.Suggestions = []Suggestion{{Kind: "new", Name: "n", Reason: "r"}}
		require.NoError(t, NewSender().Send(t.Context(), srv.URL, ev))
		assert.Contains(t, string(body), `"suggestions":[{"kind":"new","name":"n","reason":"r"}]`)
	})

	t.Run("posts the event as json", func(t *testing.T) {
		var method, contentType string
		var body []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method = r.Method
			contentType = r.Header.Get("Content-Type")
			body, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()

		require.NoError(t, NewSender().Send(t.Context(), srv.URL, sampleEvent()))
		assert.Equal(t, http.MethodPost, method)
		assert.Equal(t, "application/json", contentType)
		assert.JSONEq(t, `{"event":"run_finished","flow":"intake","run_id":"run-1","status":"failed","error":"boom","summary":{"projects":2},"report_path":"#/runs/run-1"}`, string(body))
	})

	t.Run("error is omitted when nil and summary stays an object", func(t *testing.T) {
		var body []byte
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			body, _ = io.ReadAll(r.Body)
		}))
		defer srv.Close()

		ev := sampleEvent()
		ev.Error = nil
		ev.Summary = map[string]int{}
		require.NoError(t, NewSender().Send(t.Context(), srv.URL, ev))
		var decoded map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(body, &decoded))
		assert.NotContains(t, decoded, "error")
		assert.JSONEq(t, `{}`, string(decoded["summary"]))
	})

	t.Run("non 2xx is an upstream error without the url", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		err := NewSender().Send(t.Context(), srv.URL+"/secret-token", sampleEvent())
		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "secret-token")
	})

	t.Run("unreachable endpoint is an upstream error without the url", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		target := srv.URL + "/secret-token"
		srv.Close()

		err := NewSender().Send(t.Context(), target, sampleEvent())
		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.NotContains(t, err.Error(), "secret-token")
	})

	t.Run("redirect is not followed", func(t *testing.T) {
		var hits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			hits.Add(1)
		}))
		defer target.Close()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
		}))
		defer srv.Close()

		err := NewSender().Send(t.Context(), srv.URL, sampleEvent())
		require.ErrorIs(t, err, domain.ErrUpstream)
		assert.Zero(t, hits.Load())
	})

	t.Run("malformed url is a validation error", func(t *testing.T) {
		err := NewSender().Send(context.Background(), "http://bad host/", sampleEvent())
		require.ErrorIs(t, err, domain.ErrValidation)
	})
}

func TestValidateURL(t *testing.T) {
	t.Run("http url accepted", func(t *testing.T) {
		require.NoError(t, ValidateURL("http://localhost:8080/hook"))
	})

	t.Run("https url with query accepted", func(t *testing.T) {
		require.NoError(t, ValidateURL("https://example.org/hook?token=abc"))
	})

	t.Run("empty rejected", func(t *testing.T) {
		require.ErrorIs(t, ValidateURL(""), domain.ErrValidation)
	})

	t.Run("relative url rejected", func(t *testing.T) {
		require.ErrorIs(t, ValidateURL("/hook"), domain.ErrValidation)
	})

	t.Run("other scheme rejected", func(t *testing.T) {
		require.ErrorIs(t, ValidateURL("ftp://example.org/hook"), domain.ErrValidation)
	})

	t.Run("missing host rejected", func(t *testing.T) {
		require.ErrorIs(t, ValidateURL("https:///hook"), domain.ErrValidation)
	})

	t.Run("unparsable rejected", func(t *testing.T) {
		require.ErrorIs(t, ValidateURL("http://bad host/"), domain.ErrValidation)
	})
}

func TestEventJSON(t *testing.T) {
	t.Run("without proposals the key is absent", func(t *testing.T) {
		body, err := json.Marshal(sampleEvent())
		require.NoError(t, err)
		assert.NotContains(t, string(body), "proposals")
	})

	t.Run("with proposals they are listed", func(t *testing.T) {
		ev := sampleEvent()
		ev.Proposals = []Proposal{{Kind: "skill", Name: "demo", Reason: "why"}}
		body, err := json.Marshal(ev)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"proposals":[{"kind":"skill","name":"demo","reason":"why"}]`)
	})
}
