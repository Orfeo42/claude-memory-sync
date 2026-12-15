package githook

type sentinelError string

func (e sentinelError) Error() string {
	return string(e)
}

const (
	errMalformedInput   sentinelError = "malformed pre-receive input"
	errInvalidRef       sentinelError = "invalid ref"
	errBranchDeletion   sentinelError = "branch deletion is not allowed"
	errDisallowedMode   sentinelError = "disallowed file mode"
	errSecretDetected   sentinelError = "secret pattern detected in file content"
	errHiddenCharacter  sentinelError = "hidden character detected in file content"
	errUsageInvalid     sentinelError = "usage file is invalid"
	errSyncListInvalid  sentinelError = "sync list file is invalid"
	errDeletionsInvalid sentinelError = "deletions file is invalid"
)
