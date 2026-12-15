package notelinks

import (
	"regexp"
	"slices"
	"strings"
)

const (
	fenceBacktick = "```"
	fenceTilde    = "~~~"
	codeTick      = '`'
	linkOpen      = "[["
	linkClose     = "]]"
	labelSep      = "|"
	anchorSep     = "#"
	escape        = `\`
)

var linkPattern = regexp.MustCompile(`\[\[([^\[\]\n]*)\]\]`)

type link struct {
	target     string
	anchor     string
	hasAnchor  bool
	label      string
	hasLabel   bool
	escapedBar bool
}

type segment struct {
	text string
	code bool
}

func parseLink(inner string) link {
	head, label, hasLabel := strings.Cut(inner, labelSep)
	head = strings.TrimSpace(head)
	escaped := strings.HasSuffix(head, escape)
	core := strings.TrimSpace(strings.TrimSuffix(head, escape))
	target, anchor, hasAnchor := strings.Cut(core, anchorSep)
	return link{
		target:     strings.TrimSpace(target),
		anchor:     anchor,
		hasAnchor:  hasAnchor,
		label:      label,
		hasLabel:   hasLabel,
		escapedBar: escaped,
	}
}

func (l link) retargeted(newTarget string) string {
	var out strings.Builder
	out.WriteString(linkOpen + newTarget)
	if l.hasAnchor {
		out.WriteString(anchorSep + l.anchor)
	}
	if l.hasLabel {
		if l.escapedBar {
			out.WriteString(escape)
		}
		out.WriteString(labelSep + l.label)
	}
	out.WriteString(linkClose)
	return out.String()
}

func (l link) visibleText() string {
	if label := strings.TrimSpace(l.label); l.hasLabel && label != "" {
		return label
	}
	return l.target
}

func bodySegments(body string) []segment {
	var segments []segment
	var fence string
	for index, text := range slices.Collect(strings.SplitSeq(body, "\n")) {
		if index > 0 {
			segments = append(segments, segment{text: "\n", code: true})
		}
		trimmed := strings.TrimLeft(text, " \t")
		marker, opens := fenceMarker(trimmed)
		switch {
		case fence != "":
			segments = append(segments, segment{text: text, code: true})
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case opens:
			fence = marker
			segments = append(segments, segment{text: text, code: true})
		default:
			segments = append(segments, lineSegments(text)...)
		}
	}
	return segments
}

func fenceMarker(trimmed string) (string, bool) {
	for _, marker := range []string{fenceBacktick, fenceTilde} {
		if strings.HasPrefix(trimmed, marker) {
			return marker, true
		}
	}
	return "", false
}

func lineSegments(text string) []segment {
	var segments []segment
	var plain strings.Builder
	for i := 0; i < len(text); {
		if text[i] != codeTick {
			plain.WriteByte(text[i])
			i++
			continue
		}
		run := 1
		for i+run < len(text) && text[i+run] == codeTick {
			run++
		}
		ticks := text[i : i+run]
		end := strings.Index(text[i+run:], ticks)
		if end < 0 {
			plain.WriteString(ticks)
			i += run
			continue
		}
		segments = append(segments, segment{text: plain.String()})
		plain.Reset()
		codeEnd := i + run + end + run
		segments = append(segments, segment{text: text[i:codeEnd], code: true})
		i = codeEnd
	}
	return append(segments, segment{text: plain.String()})
}

func Targets(body string) []string {
	var targets []string
	for _, seg := range bodySegments(body) {
		if seg.code {
			continue
		}
		for _, match := range linkPattern.FindAllStringSubmatch(seg.text, -1) {
			target := parseLink(match[1]).target
			if target != "" && !slices.Contains(targets, target) {
				targets = append(targets, target)
			}
		}
	}
	return targets
}

func replaceLinks(text string, olds []string, newTarget string, unlink bool) string {
	return linkPattern.ReplaceAllStringFunc(text, func(match string) string {
		parsed := parseLink(linkPattern.FindStringSubmatch(match)[1])
		switch {
		case !slices.Contains(olds, parsed.target):
			return match
		case unlink:
			return parsed.visibleText()
		}
		return parsed.retargeted(newTarget)
	})
}

func rewrite(body string, olds []string, newTarget string, unlink bool) string {
	var out strings.Builder
	for _, seg := range bodySegments(body) {
		if seg.code {
			out.WriteString(seg.text)
			continue
		}
		out.WriteString(replaceLinks(seg.text, olds, newTarget, unlink))
	}
	return out.String()
}

func Retarget(body string, olds []string, newTarget string) string {
	return rewrite(body, olds, newTarget, false)
}

func Unlink(body string, olds []string) string {
	return rewrite(body, olds, "", true)
}
