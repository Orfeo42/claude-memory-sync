package synthapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type sessionBody struct {
	LogoutURL string `json:"logout_url"`
}

type sessionOutput struct {
	Body sessionBody
}

func (s *server) registerSession(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-session", Method: http.MethodGet, Path: "/api/session"}, s.getSession)
}

func (s *server) getSession(_ context.Context, _ *emptyInput) (*sessionOutput, error) {
	return &sessionOutput{Body: sessionBody{LogoutURL: s.LogoutURL}}, nil
}
