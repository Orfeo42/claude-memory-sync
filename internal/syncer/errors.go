package syncer

import "errors"

var (
	errInvalidNamespacePath = errors.New("invalid namespace path")
	errUnknownCanonicalKey  = errors.New("unknown canonical key")
)
