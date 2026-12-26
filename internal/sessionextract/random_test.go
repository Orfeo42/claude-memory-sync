package sessionextract

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/githook"
)

func TestRedactRandom(t *testing.T) {
	const marker = githook.RedactedMarker
	value := "Zq8vN3kL" + "p2Xr7Tb9"

	t.Run("replaces 11 mixed case characters and digits", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("aB3xQ9m"+"K2pL"))
	})

	t.Run("replaces 16 mixed case characters and digits", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom(value))
	})

	t.Run("replaces 32 mixed case characters and digits", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom(value+"Wd4cHj6m"+"Ys1gFa5e"))
	})

	t.Run("replaces 12 lower case characters and digits", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("k3j9x2"+"m7q4w8"))
	})

	t.Run("replaces 40 hex characters", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("9f3a1c7e5b2d8046c1e7"+"a9f4b6d20385a1b2c3d4"))
	})

	t.Run("replaces 16 characters with symbols", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("Ab3!xY7#"+"qL9$mN2&"))
	})

	t.Run("replaces base64 of 32 bytes", func(t *testing.T) {
		assert.Equal(t, marker+"=", redactRandom("7y0SfeN7lCuq0GFF5UsMY"+"ZofIjJ7LrvPvsePVWSv450="))
	})

	t.Run("replaces a value in a command argument", func(t *testing.T) {
		assert.Equal(t, "run --seed "+marker+" now", redactRandom("run --seed "+value+" now"))
	})

	t.Run("replaces a value in a URL path", func(t *testing.T) {
		assert.Equal(t, "https://h.example/hook/"+marker+"/send", redactRandom("https://h.example/hook/"+value+"/send"))
	})

	t.Run("replaces a value in JSON", func(t *testing.T) {
		assert.JSONEq(t, `{"id":"`+marker+`","n":1}`, redactRandom(`{"id":"`+value+`","n":1}`))
	})

	t.Run("keeps a camel case function name", func(t *testing.T) {
		in := "handleGatewayWebhook"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a name with a product word", func(t *testing.T) {
		in := "ListProxmoxClusters"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a test name", func(t *testing.T) {
		in := "TestRedactStrict"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a name with a version number", func(t *testing.T) {
		in := "postgresql16"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a name with a digit inside", func(t *testing.T) {
		in := "oauth2client"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a versioned package name", func(t *testing.T) {
		in := "kubernetesv1beta1"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a name with an acronym", func(t *testing.T) {
		in := "XMLHttpRequest"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a zone name", func(t *testing.T) {
		in := "us-east-1a"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps an ISO timestamp", func(t *testing.T) {
		in := "2026-01-02T03:04:05Z"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a long number", func(t *testing.T) {
		in := "123456789012345678"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a sentence", func(t *testing.T) {
		in := "the server opened a session and closed it after the request"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a short git hash", func(t *testing.T) {
		in := "3f9a2c1"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps the marker", func(t *testing.T) {
		in := "token " + marker + " end"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("replaces 24 random lower case letters", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("qzkvtrwm"+"pxjhdgfa"+"lcnbqwsx"))
	})

	t.Run("replaces 32 random lower case letters", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("hgnqzvkd"+"wpejxrtl"+"mfuobcys"+"aiqzwkvn"))
	})

	t.Run("replaces 32 random upper case letters", func(t *testing.T) {
		assert.Equal(t, marker, redactRandom("HGNQZVKD"+"WPEJXRTL"+"MFUOBCYS"+"AIQZWKVN"))
	})

	t.Run("keeps a long lower case identifier", func(t *testing.T) {
		in := "getuserbyidentifier"

		assert.Equal(t, in, redactRandom(in))
	})

	t.Run("keeps a long upper case identifier", func(t *testing.T) {
		in := "ANTHROPICMODELNAMES"

		assert.Equal(t, in, redactRandom(in))
	})
}
