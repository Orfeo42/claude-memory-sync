package flows

import (
	"regexp"
	"strconv"
	"strings"

	"claude-memory-sync/internal/domain"
)

const dreamJudgeOK = "OK"

const errDreamJudgeLines = flowError("dream judge answer is neither OK nor BLOCK lines")

var dreamJudgeBlockLine = regexp.MustCompile(`^BLOCK (\d+):`)

func dreamJudgeBlocked(answer string, judged map[int]bool) (map[int]string, error) {
	text := strings.TrimSpace(answer)
	if text == dreamJudgeOK {
		return map[int]string{}, nil
	}

	blocked := map[int]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		match := dreamJudgeBlockLine.FindStringSubmatch(line)
		if match == nil {
			return nil, domain.Error(errDreamJudgeLines, "dream judge answer line not understood")
		}
		number, err := strconv.Atoi(match[1])
		if err != nil || !judged[number] {
			return nil, domain.Error(errDreamJudgeLines, "dream judge blocked an unknown op")
		}
		blocked[number] = line
	}
	if len(blocked) == 0 {
		return nil, domain.Error(errDreamJudgeLines, "dream judge answer is empty")
	}
	return blocked, nil
}
