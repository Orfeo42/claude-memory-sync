package githook_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/githook"
)

func TestRedact(t *testing.T) {
	ghp := "ghp_" + strings.Repeat("a", 24)
	sk := "sk-" + strings.Repeat("b", 24)
	aws := "AKIA" + strings.Repeat("C", 16)
	value := strings.Repeat("x", 20)

	t.Run("no secret unchanged", func(t *testing.T) {
		in := []byte("nothing to see, password: short\n")
		assert.Equal(t, in, githook.Redact(in))
	})

	t.Run("password keeps key and separator", func(t *testing.T) {
		assert.Equal(t, "password: [REDACTED]", string(githook.Redact([]byte("password: "+value))))
	})

	t.Run("api key assignment", func(t *testing.T) {
		assert.Equal(t, "api_key=[REDACTED] end", string(githook.Redact([]byte("api_key="+value+" end"))))
	})

	t.Run("ghp token inside sentence", func(t *testing.T) {
		assert.Equal(t, "use [REDACTED] now", string(githook.Redact([]byte("use "+ghp+" now"))))
	})

	t.Run("sk token", func(t *testing.T) {
		assert.Equal(t, "[REDACTED]", string(githook.Redact([]byte(sk))))
	})

	t.Run("aws key", func(t *testing.T) {
		assert.Equal(t, "key [REDACTED]", string(githook.Redact([]byte("key "+aws))))
	})

	t.Run("private key block replaced and trailing text kept", func(t *testing.T) {
		in := "before\n-----BEGIN RSA PRIVATE KEY-----\nabc\ndef\n-----END RSA PRIVATE KEY-----\nafter\n"
		assert.Equal(t, "before\n[REDACTED]\nafter\n", string(githook.Redact([]byte(in))))
	})

	t.Run("private key without end redacts header and key lines", func(t *testing.T) {
		in := "before\n-----BEGIN PRIVATE KEY-----\nabc\ndef\n"
		assert.Equal(t, "before\n[REDACTED]\n", string(githook.Redact([]byte(in))))
	})

	t.Run("header mentioned in a sentence keeps following text", func(t *testing.T) {
		in := "Use header -----BEGIN PRIVATE KEY----- to detect keys.\n\nMore important text."
		assert.Equal(t, "Use header [REDACTED] to detect keys.\n\nMore important text.", string(githook.Redact([]byte(in))))
	})

	t.Run("unterminated header with three base64 lines keeps prose", func(t *testing.T) {
		in := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADAN\nBgkqhkiG9w0B+/==\nAbC123\nsome prose here\n"
		assert.Equal(t, "[REDACTED]\nsome prose here\n", string(githook.Redact([]byte(in))))
	})

	t.Run("multiple secrets", func(t *testing.T) {
		in := "token: " + value + "\n" + ghp + "\n" + aws + "\n"
		assert.Equal(t, "token: [REDACTED]\n[REDACTED]\n[REDACTED]\n", string(githook.Redact([]byte(in))))
	})

	t.Run("result never matches contains secret", func(t *testing.T) {
		in := []byte("secret = " + value + " " + sk + "\n-----BEGIN EC PRIVATE KEY-----\nzz")
		assert.True(t, githook.ContainsSecret(in))
		assert.False(t, githook.ContainsSecret(githook.Redact(in)))
	})

	t.Run("idempotent", func(t *testing.T) {
		once := githook.Redact([]byte("password: " + value + " " + ghp))
		assert.Equal(t, once, githook.Redact(once))
	})
}
