package hiddentext_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"claude-memory-sync/internal/hiddentext"
)

func TestClean(t *testing.T) {
	t.Run("clean input unchanged", func(t *testing.T) {
		in := []byte("hello wörld\n")
		assert.Equal(t, in, hiddentext.Clean(in))
	})

	t.Run("zero-width space removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\u200Bb"))))
	})

	t.Run("bidi override removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\u202Eb"))))
	})

	t.Run("tag characters removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\U000E0041\U000E007Fb"))))
	})

	t.Run("vertical tab and form feed become newline", func(t *testing.T) {
		assert.Equal(t, "a\nb\nc", string(hiddentext.Clean([]byte("a\vb\fc"))))
	})

	t.Run("hangul filler becomes space", func(t *testing.T) {
		assert.Equal(t, "a b c", string(hiddentext.Clean([]byte("a\u3164b\u180Ec"))))
	})

	t.Run("bom at start kept", func(t *testing.T) {
		in := []byte("\uFEFFhello")
		assert.Equal(t, in, hiddentext.Clean(in))
	})

	t.Run("bom mid-text removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\uFEFFb"))))
	})

	t.Run("zwj inside emoji sequence kept", func(t *testing.T) {
		in := []byte("👨\u200d👩")
		assert.Equal(t, in, hiddentext.Clean(in))
	})

	t.Run("zwj between ascii letters removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\u200Db"))))
	})

	t.Run("zwj next to removed character is removed", func(t *testing.T) {
		out := hiddentext.Clean([]byte("é\u200D\u200B\u200Dé"))
		_, found := hiddentext.Find(out)
		assert.False(t, found)
	})

	t.Run("invalid utf8 untouched", func(t *testing.T) {
		assert.Equal(t, []byte{'a', 0xFF, 'b'}, hiddentext.Clean([]byte{'a', 0xFF, 0xE2, 0x80, 0x8B, 'b'}))
	})

	t.Run("result passes find for mixed input", func(t *testing.T) {
		out := hiddentext.Clean([]byte("a\u200Bb\u202Ec\vd\u3164e\uFEFFf\U000E0041g👨\u200d👩\u200Dh"))
		_, found := hiddentext.Find(out)
		assert.False(t, found)
	})

	t.Run("idempotent", func(t *testing.T) {
		once := hiddentext.Clean([]byte("a\u200Bb\vc\u3164d\u200De"))
		assert.Equal(t, once, hiddentext.Clean(once))
	})

	t.Run("bytes hidden as variation selectors removed", func(t *testing.T) {
		assert.Equal(t, "ab", string(hiddentext.Clean([]byte("a\U000E0148\U000E0155b"))))
	})

	t.Run("run of directional marks and joiners passes find", func(t *testing.T) {
		out := hiddentext.Clean([]byte("é\u200E\u200F\u200D\u061C\u200C\u200Eé"))
		_, found := hiddentext.Find(out)
		assert.False(t, found)
		assert.Equal(t, "é\u200Eé", string(out))
	})

	t.Run("next line becomes newline", func(t *testing.T) {
		assert.Equal(t, "a\nb", string(hiddentext.Clean([]byte("a\u0085b"))))
	})

	t.Run("line and paragraph separators become newline", func(t *testing.T) {
		assert.Equal(t, "a\nb\nc", string(hiddentext.Clean([]byte("a\u2028b\u2029c"))))
	})

	t.Run("joiners between no-break spaces removed", func(t *testing.T) {
		out := hiddentext.Clean([]byte("a\u00A0\u200D\u00A0\u200C\u00A0b"))
		assert.Equal(t, "a\u00A0\u00A0\u00A0b", string(out))
	})

	t.Run("heart on fire unchanged", func(t *testing.T) {
		in := []byte("\u2764\uFE0F\u200D\U0001F525")
		assert.Equal(t, in, hiddentext.Clean(in))
	})

	t.Run("joiner after a removed selector is removed", func(t *testing.T) {
		assert.Equal(t, "a\u00E9", string(hiddentext.Clean([]byte("a\uFE0F\u200D\u00E9"))))
	})
}
