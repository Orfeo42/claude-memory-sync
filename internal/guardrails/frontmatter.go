package guardrails

import (
	"errors"

	"claude-memory-sync/internal/frontmatter"
)

func ValidateFrontmatter(content []byte) error {
	doc, err := frontmatter.Parse(content)
	if errors.Is(err, frontmatter.ErrToolShaped) {
		return ErrToolShapedFrontmatter
	}
	if err != nil {
		return ErrNoFrontmatter
	}

	err = doc.Complete()
	switch {
	case errors.Is(err, frontmatter.ErrAbsent):
		return ErrNoFrontmatter
	case errors.Is(err, frontmatter.ErrNoName):
		return ErrMissingName
	case errors.Is(err, frontmatter.ErrNoDescription):
		return ErrMissingDescription
	case errors.Is(err, frontmatter.ErrNoType):
		return ErrMissingType
	}
	return nil
}
