package synthapi

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSession(t *testing.T) {
	t.Run("returns the logout url", func(t *testing.T) {
		rec := do(t, New(Deps{LogoutURL: "/oauth2/sign_out"}), http.MethodGet, "/api/session", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"logout_url":"/oauth2/sign_out"}`, rec.Body.String())
	})

	t.Run("returns an empty string without a logout url", func(t *testing.T) {
		rec := do(t, New(Deps{}), http.MethodGet, "/api/session", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"logout_url":""}`, rec.Body.String())
	})
}
