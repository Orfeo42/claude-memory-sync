package synthapi

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/frontmatter"
	"claude-memory-sync/internal/layout"
	"claude-memory-sync/internal/library"
	"claude-memory-sync/internal/llm"

	"github.com/danielgtaylor/huma/v2"
)

const (
	libraryChatPrompt   = "library-chat"
	libraryRevisePrompt = "library-revise"
	fenceMarker         = "```"
	assistantTurn       = "\n[assistant]"
)

type libraryFileInput struct {
	Path string `query:"path" required:"true" minLength:"1"`
}

type libraryChatInput struct {
	Body struct {
		Path    string     `json:"path" minLength:"1"`
		Message string     `json:"message" minLength:"1" maxLength:"20000"`
		Model   string     `json:"model" enum:"sonnet,opus,haiku"`
		History []chatTurn `json:"history" maxItems:"50"`
	}
}

type libraryRevisionInput struct {
	Body struct {
		Path    string     `json:"path" minLength:"1"`
		Model   string     `json:"model" enum:"sonnet,opus,haiku"`
		History []chatTurn `json:"history" minItems:"1" maxItems:"50"`
	}
}

type librarySaveInput struct {
	Body struct {
		Path       string `json:"path" minLength:"1"`
		Content    string `json:"content"`
		BaseSHA256 string `json:"base_sha256" minLength:"1"`
		Reason     string `json:"reason,omitempty" maxLength:"200"`
	}
}

type libraryListOutput struct {
	Body library.Listing
}

type libraryFileOutput struct {
	Body library.Document
}

type libraryRevisionOutput struct {
	Body struct {
		Content    string `json:"content"`
		BaseSHA256 string `json:"base_sha256"`
		Diff       string `json:"diff"`
	}
}

type librarySaveOutput struct {
	Body struct {
		Change changes.Change `json:"change"`
	}
}

func (s *server) registerLibrary(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "list-library", Method: http.MethodGet, Path: "/api/library"}, s.listLibrary)
	huma.Register(api, huma.Operation{OperationID: "get-library-file", Method: http.MethodGet, Path: "/api/library/file"}, s.getLibraryFile)
	huma.Register(api, huma.Operation{OperationID: "save-library-file", Method: http.MethodPut, Path: "/api/library/file"}, s.saveLibraryFile)
	huma.Register(api, huma.Operation{OperationID: "chat-library", Method: http.MethodPost, Path: "/api/library/chat", MaxBodyBytes: chatMaxBodySize}, s.chatLibrary)
	huma.Register(api, huma.Operation{OperationID: "revise-library", Method: http.MethodPost, Path: "/api/library/revision", MaxBodyBytes: chatMaxBodySize}, s.reviseLibrary)
}

func (s *server) listLibrary(ctx context.Context, _ *emptyInput) (*libraryListOutput, error) {
	listing, err := s.Library.List(ctx)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &libraryListOutput{Body: listing}, nil
}

func (s *server) getLibraryFile(ctx context.Context, in *libraryFileInput) (*libraryFileOutput, error) {
	file, err := s.Library.Read(ctx, in.Path)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	return &libraryFileOutput{Body: file}, nil
}

func (s *server) saveLibraryFile(ctx context.Context, in *librarySaveInput) (*librarySaveOutput, error) {
	change, err := s.Library.Save(ctx, library.SaveRequest{
		Path:       in.Body.Path,
		Content:    in.Body.Content,
		BaseSHA256: in.Body.BaseSHA256,
		Reason:     in.Body.Reason,
	})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &librarySaveOutput{}
	out.Body.Change = change
	return out, nil
}

func (s *server) chatLibrary(ctx context.Context, in *libraryChatInput) (*chatOutput, error) {
	file, err := s.Library.Read(ctx, in.Body.Path)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	system, err := s.Settings.Prompt(ctx, libraryChatPrompt)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	parts := slices.Concat(
		[]string{system, fileSection(file)},
		conversation(in.Body.History),
		[]string{"[user]\n" + in.Body.Message, assistantTurn},
	)

	reply, err := s.LLM.Run(ctx, llm.Request{Model: in.Body.Model, Prompt: strings.Join(parts, "\n")})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &chatOutput{}
	out.Body.Reply = reply
	return out, nil
}

func (s *server) reviseLibrary(ctx context.Context, in *libraryRevisionInput) (*libraryRevisionOutput, error) {
	file, err := s.Library.Read(ctx, in.Body.Path)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}
	system, err := s.Settings.Prompt(ctx, libraryRevisePrompt)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	parts := slices.Concat(
		[]string{system, fileSection(file)},
		conversation(in.Body.History),
		[]string{assistantTurn},
	)

	reply, err := s.LLM.Run(ctx, llm.Request{Model: in.Body.Model, Prompt: strings.Join(parts, "\n")})
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	proposed := cleanRevision(reply)
	if strings.TrimSpace(proposed) == "" {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "the revision is empty"))
	}
	if proposed != file.Content && layout.Classify(file.Path).Kind == layout.KindNote {
		proposed = string(frontmatter.SetUpdated([]byte(proposed), frontmatter.UpdatedOf([]byte(file.Content))))
	}
	if proposed == file.Content {
		return nil, toHumaError(ctx, domain.Error(domain.ErrValidation, "the revision changes nothing"))
	}
	diff, err := s.Library.Diff(ctx, file.Path, file.Content, proposed)
	if err != nil {
		return nil, toHumaError(ctx, err)
	}

	out := &libraryRevisionOutput{}
	out.Body.Content = proposed
	out.Body.BaseSHA256 = file.SHA256
	out.Body.Diff = diff
	return out, nil
}

func fileSection(file library.Document) string {
	return "\n=== file: " + file.Path + " ===\n" + file.Content
}

func conversation(history []chatTurn) []string {
	parts := make([]string, 0, len(history)+1)
	parts = append(parts, "\n=== conversation ===")
	for _, turn := range history {
		parts = append(parts, "["+turn.Role+"]\n"+turn.Content)
	}
	return parts
}

func cleanRevision(reply string) string {
	text := strings.TrimSpace(reply)
	lines := strings.Split(text, "\n")
	last := len(lines) - 1
	if last >= 1 && strings.HasPrefix(lines[0], fenceMarker) && lines[last] == fenceMarker {
		text = strings.Join(lines[1:last], "\n")
	}
	return strings.TrimRight(text, "\n") + "\n"
}
