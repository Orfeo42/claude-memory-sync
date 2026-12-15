package guardrails

type guardrailError string

func (e guardrailError) Error() string {
	return string(e)
}

const (
	ErrInvalidFilename       guardrailError = "invalid entry filename"
	ErrReservedFilename      guardrailError = "file name is reserved"
	ErrNoFrontmatter         guardrailError = "entry is missing YAML frontmatter"
	ErrMissingName           guardrailError = "frontmatter is missing a non-empty name field"
	ErrMissingDescription    guardrailError = "frontmatter is missing a non-empty description field"
	ErrMissingType           guardrailError = "frontmatter has no type"
	ErrToolShapedFrontmatter guardrailError = "frontmatter must use type and applies_to, not metadata or paths"
	ErrSecretDetected        guardrailError = "secret pattern detected in content"
	ErrHiddenCharacter       guardrailError = "hidden character detected in content"
)
