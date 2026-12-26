package sessionextract

import (
	"regexp"
	"strings"
)

const (
	minFollowedLength = 4
	trailingMarks     = ".,:;"
)

var (
	savedOutputPattern   = regexp.MustCompile(`[^\s"'<>()]*/(?:tool-results/[^\s"'<>()]+|tasks/[^\s"'<>()]+\.output)`)
	backgroundIDPattern  = regexp.MustCompile(`\bID: ([A-Za-z0-9_-]+)`)
	redirectPattern      = regexp.MustCompile(`>>?[ \t]*["']?([^\s"'|;&<>()]+)`)
	teePattern           = regexp.MustCompile(`\btee(?:[ \t]+-\S+)*[ \t]+["']?([^\s"'|;&<>()-][^\s"'|;&<>()]*)`)
	outputFilePattern    = regexp.MustCompile(`(?:^|\s)(?:-o|--out|--output)(?:=|[ \t]+)["']?([^\s"'|;&<>(){}=]*[./][^\s"'|;&<>(){}=]*)(?:["'\s|;&)]|$)`)
	standardStreamTarget = regexp.MustCompile(`^/dev/(?:null|stdout|stderr)$`)
)

func (s *session) follow(name string) {
	name = strings.TrimPrefix(strings.TrimRight(name, trailingMarks), "./")
	if len(name) < minFollowedLength || standardStreamTarget.MatchString(name) {
		return
	}
	s.followed = append(s.followed, name)
}

func (s *session) followOutput(text string) {
	for _, saved := range savedOutputPattern.FindAllString(text, -1) {
		s.follow(saved)
	}
	for _, match := range backgroundIDPattern.FindAllStringSubmatch(text, -1) {
		s.follow(match[1])
	}
}

func (s *session) followTargets(command string) {
	for _, pattern := range []*regexp.Regexp{redirectPattern, teePattern, outputFilePattern} {
		for _, match := range pattern.FindAllStringSubmatch(command, -1) {
			s.follow(match[1])
		}
	}
}

func (s *session) follows(texts []string) bool {
	for _, text := range texts {
		for _, name := range s.followed {
			if strings.Contains(text, name) {
				return true
			}
		}
	}
	return false
}
