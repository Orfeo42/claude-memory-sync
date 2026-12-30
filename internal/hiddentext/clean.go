package hiddentext

import "unicode/utf8"

const (
	verticalTab        rune = 0x0B
	formFeed           rune = 0x0C
	nextLine           rune = 0x85
	lineSeparator      rune = 0x2028
	paragraphSeparator rune = 0x2029
	hangulChoseongFill rune = 0x115F
	hangulJungseongFil rune = 0x1160
	hangulFiller       rune = 0x3164
	halfwidthHangul    rune = 0xFFA0
	mongolianSeparator rune = 0x180E
)

func Clean(data []byte) []byte {
	for {
		if _, found := Find(data); !found {
			return data
		}

		data = cleanPass(data)
	}
}

func cleanPass(data []byte) []byte {
	out := make([]byte, 0, len(data))
	prev := noRune
	for offset := 0; offset < len(data); {
		r, size := utf8.DecodeRune(data[offset:])
		if r == utf8.RuneError && size == 1 {
			out = append(out, data[offset])
			prev = noRune
			offset++
			continue
		}

		next := noRune
		nr, nsize := utf8.DecodeRune(data[offset+size:])
		if nr != utf8.RuneError || nsize > 1 {
			next = nr
		}

		switch {
		case !isOffending(r, prev, next, offset):
			out = append(out, data[offset:offset+size]...)
		case r == verticalTab, r == formFeed, r == nextLine, r == lineSeparator, r == paragraphSeparator:
			out = append(out, '\n')
		case r == hangulChoseongFill, r == hangulJungseongFil, r == hangulFiller, r == halfwidthHangul, r == mongolianSeparator:
			out = append(out, ' ')
		}

		prev = r
		offset += size
	}

	return out
}
