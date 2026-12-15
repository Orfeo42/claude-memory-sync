package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

const (
	apiTitle   = "memory-sync"
	apiVersion = "1.0.0"
	syncPrefix = "/v1/sync/"
)

func New(syncHandler http.Handler) http.Handler {
	mux := http.NewServeMux()
	humaAPI := humago.New(mux, huma.DefaultConfig(apiTitle, apiVersion))

	registerOperations(humaAPI)
	mux.Handle(syncPrefix, syncHandler)

	return mux
}
