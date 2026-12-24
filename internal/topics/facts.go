package topics

import "bytes"

const (
	headerFacts   = "## Facts"
	sectionPrefix = "## "
)

func WithoutFacts(page []byte) []byte {
	kept := make([]byte, 0, len(page))
	inFacts := false
	for line := range bytes.Lines(page) {
		if bytes.HasPrefix(line, []byte(sectionPrefix)) {
			inFacts = string(bytes.TrimSuffix(line, []byte("\n"))) == headerFacts
		}
		if !inFacts {
			kept = append(kept, line...)
		}
	}
	if inFacts && bytes.HasSuffix(kept, []byte("\n\n")) {
		return bytes.TrimSuffix(kept, []byte("\n"))
	}
	return kept
}
