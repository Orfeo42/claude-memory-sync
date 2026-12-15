package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"claude-memory-sync/internal/api"
	"claude-memory-sync/internal/syncwire"

	"github.com/stretchr/testify/assert"
)

var stubSyncHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusTeapot)
})

func doRequest(handler http.Handler, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	t.Run("requires no auth", func(t *testing.T) {
		handler := api.New(stubSyncHandler)

		rec := doRequest(handler, http.MethodGet, "/v1/healthz")
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}

func TestSyncRouteMounting(t *testing.T) {
	t.Run("delegates sync paths to the sync handler", func(t *testing.T) {
		handler := api.New(stubSyncHandler)

		for _, path := range []string{syncwire.PathPush, syncwire.PathManifest, syncwire.PathFiles} {
			rec := doRequest(handler, http.MethodPost, path)
			assert.Equal(t, http.StatusTeapot, rec.Code, path)
		}
	})

	t.Run("does not serve the git protocol", func(t *testing.T) {
		handler := api.New(stubSyncHandler)

		rec := doRequest(handler, http.MethodGet, "/git/canonical.git/info/refs")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
