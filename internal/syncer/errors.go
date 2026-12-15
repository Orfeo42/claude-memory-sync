package syncer

import "errors"

var (
	errInvalidNamespacePath = errors.New("invalid namespace path")
	errUnknownCanonicalKey  = errors.New("unknown canonical key")
	errNoLocalRoot          = errors.New("no local root for namespace path")
)
