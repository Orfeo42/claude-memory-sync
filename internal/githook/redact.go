package githook

const RedactedMarker = "[REDACTED]"

func Redact(data []byte) []byte {
	out := privateKeyBlockPattern.ReplaceAllLiteral(data, []byte(RedactedMarker))
	out = keyValueRedactPattern.ReplaceAll(out, []byte("${1}"+RedactedMarker))

	return tokenRedactPattern.ReplaceAllLiteral(out, []byte(RedactedMarker))
}
