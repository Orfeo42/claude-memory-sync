package hiddentext

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

const (
	arabicLetterMark rune = 0x061C
	zwnj             rune = 0x200C
	zwj              rune = 0x200D
	leftToRightMark  rune = 0x200E
	rightToLeftMark  rune = 0x200F
	vs15             rune = 0xFE0E
	vs16             rune = 0xFE0F
	bom              rune = 0xFEFF
	maxASCII         rune = 0x7F
	noRune           rune = -1
	minCodeWidth          = 4
)

type Finding struct {
	Offset int
	Rune   rune
}

func (f Finding) CodePoint() string {
	return fmt.Sprintf("U+%0*X", minCodeWidth, f.Rune)
}

func Find(data []byte) (Finding, bool) {
	prev := noRune
	for offset := 0; offset < len(data); {
		r, size := utf8.DecodeRune(data[offset:])
		if r == utf8.RuneError && size == 1 {
			prev = noRune
			offset++
			continue
		}

		next := noRune
		nr, nsize := utf8.DecodeRune(data[offset+size:])
		if nr != utf8.RuneError || nsize > 1 {
			next = nr
		}

		if isOffending(r, prev, next, offset) {
			return Finding{Offset: offset, Rune: r}, true
		}

		prev = r
		offset += size
	}

	return Finding{}, false
}

func isOffending(r, prev, next rune, offset int) bool {
	switch r {
	case bom:
		return offset != 0
	case zwnj:
		return !isPlainNonASCII(prev) || !isPlainNonASCII(next)
	case zwj:
		return !isPlainNonASCII(prev) && prev != vs16 || !isPlainNonASCII(next)
	case vs15, vs16:
		return !isPlainNonASCII(prev) && !isKeycapBase(prev)
	case arabicLetterMark, leftToRightMark, rightToLeftMark:
		return isInvisible(prev)
	}

	return isInvisible(r)
}

func isInvisible(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' || unicode.Is(unicode.Prepended_Concatenation_Mark, r) {
		return false
	}

	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point, unicode.Zl, unicode.Zp)
}

func isPlainNonASCII(r rune) bool {
	return r > maxASCII && !isInvisible(r) && !unicode.IsSpace(r)
}

func isKeycapBase(r rune) bool {
	return r >= '0' && r <= '9' || r == '#' || r == '*'
}
