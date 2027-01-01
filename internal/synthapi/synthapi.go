package synthapi

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"time"

	"claude-memory-sync/internal/changes"
	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/extractstore"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/footprint"
	"claude-memory-sync/internal/knowgraph"
	"claude-memory-sync/internal/library"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/overview"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/repeats"
	"claude-memory-sync/internal/runs"
	"claude-memory-sync/internal/sessionextract"
	"claude-memory-sync/internal/synthsettings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

const (
	apiTitle   = "synth"
	apiVersion = "1.0.0"
	apiPrefix  = "/api/"
)

//go:generate go tool moq -out synthapi_mock.go . Pipeline:MockPipeline Settings:MockSettings Flows:MockFlows Scheduler:MockScheduler LLM:MockLLM Graph:MockGraph Changes:MockChanges ChangeUndo:MockChangeUndo Library:MockLibrary SyncStatus:MockSyncStatus MachineRegistry:MockMachineRegistry Overview:MockOverview Extracts:MockExtracts Repeats:MockRepeats Habits:MockHabits

type Pipeline interface {
	List(ctx context.Context, params client.ListParams) ([]pipeline.Proposal, error)
	Get(ctx context.Context, id string) (pipeline.ProposalDetail, error)
	Decide(ctx context.Context, id string, req client.DecideRequest) (pipeline.Proposal, error)
	Revise(ctx context.Context, id string, req client.ReviseRequest) (pipeline.Proposal, error)
	Retry(ctx context.Context, id, actor string) (pipeline.Proposal, error)
	ListRuns(ctx context.Context, params client.ListRunsParams) ([]runs.Run, error)
	GetRun(ctx context.Context, runID string) (runs.RunDetail, error)
}

type PromptSettings interface {
	Prompt(ctx context.Context, name string) (string, error)
	Prompts(ctx context.Context) ([]synthsettings.PromptInfo, error)
	GetPrompt(ctx context.Context, name string) (synthsettings.Prompt, error)
	SetPrompt(ctx context.Context, name, content string) (synthsettings.Prompt, error)
	ResetPrompt(ctx context.Context, name string) (synthsettings.Prompt, error)
	PromptHistory(ctx context.Context, name string, limit int) ([]synthsettings.PromptVersion, error)
}

type ParamSettings interface {
	Params(ctx context.Context) ([]synthsettings.Param, error)
	SetParam(ctx context.Context, key, value string) (synthsettings.Param, error)
	ResetParam(ctx context.Context, key string) (synthsettings.Param, error)
}

type ScheduleSettings interface {
	Schedule(ctx context.Context, flow flows.Name) (string, error)
	SetSchedule(ctx context.Context, flow flows.Name, cron string) (string, error)
	ResetSchedule(ctx context.Context, flow flows.Name) (string, error)
}

type TokenSettings interface {
	SetToken(ctx context.Context, token string) (synthsettings.TokenStatus, error)
	ClearToken(ctx context.Context) (synthsettings.TokenStatus, error)
	TokenStatus(ctx context.Context) (synthsettings.TokenStatus, error)
}

type Settings interface {
	PromptSettings
	ParamSettings
	ScheduleSettings
	TokenSettings
}

type Flows interface {
	Run(ctx context.Context, flow flows.Name, trigger runs.Trigger) (string, error)
	Running(flow flows.Name) bool
}

type Scheduler interface {
	Reload(ctx context.Context, flow flows.Name) error
}

type LLM interface {
	Run(ctx context.Context, req llm.Request) (string, error)
}

type Graph interface {
	View(ctx context.Context, filter knowgraph.Filter) (knowgraph.Graph, error)
	Report(ctx context.Context) (knowgraph.Overview, error)
	Node(ctx context.Context, id string) (knowgraph.NodeDetail, error)
	Search(ctx context.Context, query knowgraph.SearchQuery) (knowgraph.SearchResult, error)
	Neighbourhood(ctx context.Context, id string, depth int) (knowgraph.Graph, error)
}

type Overview interface {
	Build(ctx context.Context, now time.Time) (overview.Overview, error)
}

type Changes interface {
	ListChanges(ctx context.Context, params client.ListChangesParams) ([]changes.Change, error)
	GetChange(ctx context.Context, id string) (changes.Change, error)
}

type ChangeUndo interface {
	Undo(ctx context.Context, id string) (changes.Change, error)
}

type Library interface {
	List(ctx context.Context) (library.Listing, error)
	Read(ctx context.Context, path string) (library.Document, error)
	Diff(ctx context.Context, path, oldContent, newContent string) (string, error)
	Save(ctx context.Context, req library.SaveRequest) (changes.Change, error)
}

type FootprintFunc func(workDir string, now time.Time) (footprint.Report, error)

type Deps struct {
	Pipeline   Pipeline
	Settings   Settings
	Flows      Flows
	Scheduler  Scheduler
	LLM        LLM
	Footprint  FootprintFunc
	Graph      Graph
	Usage      knowgraph.UsageSource
	Changes    Changes
	ChangeUndo ChangeUndo
	Library    Library
	Overview   Overview
	Sync       SyncStatus
	Registry   MachineRegistry
	Extracts   Extracts
	Repeats    Repeats
	Habits     Habits
	WorkDir    string
	WebDir     string
	LogoutURL  string
}

type server struct {
	Deps
}

type emptyInput struct{}

func New(deps Deps) http.Handler {
	mux := http.NewServeMux()

	config := huma.DefaultConfig(apiTitle, apiVersion)
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = ""
	config.SchemasPath = "/api/schemas"
	config.CreateHooks = nil
	config.Components.Schemas = huma.NewMapRegistry("#/components/schemas/", func(t reflect.Type, hint string) string {
		name := huma.DefaultSchemaNamer(t, hint)
		if t.PkgPath() == reflect.TypeFor[extractstore.Listing]().PkgPath() || t.PkgPath() == reflect.TypeFor[sessionextract.Entry]().PkgPath() {
			return "Extract" + name
		}
		if t.PkgPath() == reflect.TypeFor[repeats.Listing]().PkgPath() {
			return "Repeat" + name
		}
		return name
	})
	humaAPI := humago.New(mux, config)

	s := &server{Deps: deps}
	s.registerProposals(humaAPI)
	s.registerFlows(humaAPI)
	s.registerRuns(humaAPI)
	s.registerPrompts(humaAPI)
	s.registerSettings(humaAPI)
	s.registerReport(humaAPI)
	s.registerGraph(humaAPI)
	s.registerChanges(humaAPI)
	s.registerLibrary(humaAPI)
	s.registerSync(humaAPI)
	s.registerOverview(humaAPI)
	s.registerSession(humaAPI)
	s.registerExtracts(humaAPI)
	s.registerRepeats(humaAPI)
	s.registerHabits(humaAPI)

	mux.Handle(apiPrefix, http.NotFoundHandler())
	mux.Handle("/", spaHandler(deps.WebDir))

	return mux
}

func toHumaError(ctx context.Context, err error) error {
	status := domain.StatusCodeFromError(err)
	if errors.Is(err, domain.ErrValidation) {
		status = http.StatusUnprocessableEntity
	}

	switch {
	case errors.Is(err, domain.ErrUpstream):
		domain.LogWarn(ctx, "synth request failed upstream", err)
	case status >= http.StatusInternalServerError:
		domain.LogError(ctx, "synth request failed", err)
	}

	return huma.NewError(status, domain.UserMessage(err))
}
