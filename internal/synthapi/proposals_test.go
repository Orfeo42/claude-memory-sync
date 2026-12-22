package synthapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"claude-memory-sync/internal/domain"
	"claude-memory-sync/internal/flows"
	"claude-memory-sync/internal/library"
	"claude-memory-sync/internal/llm"
	"claude-memory-sync/internal/pipeline"
	"claude-memory-sync/internal/pipeline/client"
	"claude-memory-sync/internal/runs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestListProposals(t *testing.T) {
	t.Run("default merges four statuses newest first", func(t *testing.T) {
		var statuses []pipeline.Status
		pl := &MockPipeline{ListFunc: func(_ context.Context, p client.ListParams) ([]pipeline.Proposal, error) {
			statuses = append(statuses, *p.Status)
			assert.Equal(t, 200, p.Limit)
			byStatus := map[pipeline.Status][]pipeline.Proposal{
				pipeline.StatusPending:  {testProposal("p1", pipeline.StatusPending, t0)},
				pipeline.StatusFailed:   {testProposal("f1", pipeline.StatusFailed, t0.Add(2*time.Hour))},
				pipeline.StatusApproved: {testProposal("a1", pipeline.StatusApproved, t0.Add(time.Hour))},
			}
			return byStatus[*p.Status], nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals", "")

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Proposals []pipeline.Proposal `json:"proposals"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Len(t, body.Proposals, 3)
		assert.Equal(t, "f1", body.Proposals[0].ID)
		assert.Equal(t, "a1", body.Proposals[1].ID)
		assert.Equal(t, "p1", body.Proposals[2].ID)
		assert.Equal(t, []pipeline.Status{pipeline.StatusPending, pipeline.StatusFailed, pipeline.StatusApproved, pipeline.StatusApplying}, statuses)
	})

	t.Run("counts the files and deletions of each proposal", func(t *testing.T) {
		pl := &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			proposal := testProposal("p1", pipeline.StatusApplied, t0)
			proposal.Files = []pipeline.File{
				{TargetPath: skillAPath, Content: "new\n"},
				{TargetPath: skillARefPath, Delete: true},
				{TargetPath: skillBPath, Delete: true},
			}
			return []pipeline.Proposal{proposal}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals?status=applied", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"id":"p1"`)
		assert.Contains(t, rec.Body.String(), `"file_count":3`)
		assert.Contains(t, rec.Body.String(), `"deleted_count":2`)
		assert.Contains(t, rec.Body.String(), `"target_path":`)
	})

	t.Run("a proposal without files counts zero", func(t *testing.T) {
		pl := &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return []pipeline.Proposal{{ID: "p1", Status: pipeline.StatusApplied, CreatedAt: t0}}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals?status=applied", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"file_count":0`)
		assert.Contains(t, rec.Body.String(), `"deleted_count":0`)
	})

	t.Run("status filter makes a single call", func(t *testing.T) {
		pl := &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return nil, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals?status=applied", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"proposals":[]}`, rec.Body.String())
		require.Len(t, pl.ListCalls(), 1)
		assert.Equal(t, pipeline.StatusApplied, *pl.ListCalls()[0].Params.Status)
	})

	t.Run("invalid status is 422", func(t *testing.T) {
		rec := do(t, New(Deps{Pipeline: &MockPipeline{}}), http.MethodGet, "/api/proposals?status=bogus", "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		pl := &MockPipeline{ListFunc: func(_ context.Context, _ client.ListParams) ([]pipeline.Proposal, error) {
			return nil, domain.Error(domain.ErrUpstream, "pipeline down")
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestGetProposal(t *testing.T) {
	t.Run("returns detail with empty events list", func(t *testing.T) {
		pl := &MockPipeline{GetFunc: func(_ context.Context, id string) (pipeline.ProposalDetail, error) {
			return pipeline.ProposalDetail{Proposal: testProposal(id, pipeline.StatusPending, t0)}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl, Library: storeWithout()}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"events":[]`)
		assert.Contains(t, rec.Body.String(), `"id":"p1"`)
	})

	t.Run("not found is 404", func(t *testing.T) {
		pl := &MockPipeline{GetFunc: func(_ context.Context, _ string) (pipeline.ProposalDetail, error) {
			return pipeline.ProposalDetail{}, domain.Error(domain.ErrNotFound, "no such proposal")
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodGet, "/api/proposals/x", "")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("absent file is new and keeps the existing fields", func(t *testing.T) {
		lib := storeWithout()
		file := pipeline.File{TargetPath: skillAPath, Content: "text\n", Note: "why"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusPending, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"files":[{"target_path":"`+skillAPath+`","content":"text\n","note":"why","change":"new","diff":""}]`)
		assert.Empty(t, lib.DiffCalls())
	})

	t.Run("absent deleted file has no diff", func(t *testing.T) {
		lib := storeWithout()
		file := pipeline.File{TargetPath: skillAPath, Delete: true}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusApproved, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"deleted","diff":""`)
		assert.Empty(t, lib.DiffCalls())
	})

	t.Run("different content is changed with a diff", func(t *testing.T) {
		lib := storeWith("old\n")
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusFailed, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"changed","diff":"the diff"`)
		require.Len(t, lib.DiffCalls(), 1)
		assert.Equal(t, skillAPath, lib.DiffCalls()[0].Path)
		assert.Equal(t, "old\n", lib.DiffCalls()[0].OldContent)
		assert.Equal(t, "new\n", lib.DiffCalls()[0].NewContent)
	})

	t.Run("same content is unchanged", func(t *testing.T) {
		lib := storeWith("same\n")
		file := pipeline.File{TargetPath: skillAPath, Content: "same\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusApplying, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"unchanged","diff":""`)
		assert.Empty(t, lib.DiffCalls())
	})

	t.Run("present deleted file diffs to nothing", func(t *testing.T) {
		lib := storeWith("old\n")
		file := pipeline.File{TargetPath: skillAPath, Delete: true}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusPending, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"deleted","diff":"the diff"`)
		require.Len(t, lib.DiffCalls(), 1)
		assert.Equal(t, "old\n", lib.DiffCalls()[0].OldContent)
		assert.Empty(t, lib.DiffCalls()[0].NewContent)
	})

	t.Run("applied proposal is not compared", func(t *testing.T) {
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusApplied, file), Library: &MockLibrary{}}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"","diff":""`)
	})

	t.Run("rejected proposal is not compared", func(t *testing.T) {
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusRejected, file), Library: &MockLibrary{}}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"","diff":""`)
	})

	t.Run("expired proposal is not compared", func(t *testing.T) {
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusExpired, file), Library: &MockLibrary{}}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"","diff":""`)
	})

	t.Run("invalid path leaves change and diff empty", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrValidation, "proposal path is not in an allowed location")
		}}
		file := pipeline.File{TargetPath: "global/rules/a.md", Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusPending, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"change":"","diff":""`)
	})

	t.Run("read error fails the request", func(t *testing.T) {
		lib := &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
			return library.Document{}, domain.Error(domain.ErrUpstream, "down")
		}}
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusPending, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})

	t.Run("diff error fails the request", func(t *testing.T) {
		lib := storeWith("old\n")
		lib.DiffFunc = func(_ context.Context, _, _, _ string) (string, error) {
			return "", domain.Error(domain.ErrInternal, "compute diff failed")
		}
		file := pipeline.File{TargetPath: skillAPath, Content: "new\n"}
		rec := do(t, New(Deps{Pipeline: proposalWith(pipeline.StatusPending, file), Library: lib}), http.MethodGet, "/api/proposals/p1", "")

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func proposalWith(status pipeline.Status, file pipeline.File) *MockPipeline {
	return &MockPipeline{GetFunc: func(_ context.Context, id string) (pipeline.ProposalDetail, error) {
		p := testProposal(id, status, t0)
		p.Files = []pipeline.File{file}
		return pipeline.ProposalDetail{Proposal: p}, nil
	}}
}

func storeWithout() *MockLibrary {
	return &MockLibrary{ReadFunc: func(_ context.Context, _ string) (library.Document, error) {
		return library.Document{}, domain.Error(domain.ErrNotFound, "file not found at HEAD")
	}}
}

func storeWith(content string) *MockLibrary {
	return &MockLibrary{
		ReadFunc: func(_ context.Context, p string) (library.Document, error) {
			return library.Document{Path: p, Content: content}, nil
		},
		DiffFunc: func(_ context.Context, _, _, _ string) (string, error) { return "the diff", nil },
	}
}

func decisionFixtures(started chan struct{}, running bool) (*MockPipeline, *MockFlows) {
	pl := &MockPipeline{
		DecideFunc: func(_ context.Context, id string, _ client.DecideRequest) (pipeline.Proposal, error) {
			return testProposal(id, pipeline.StatusApproved, t0), nil
		},
		RetryFunc: func(_ context.Context, id, _ string) (pipeline.Proposal, error) {
			return testProposal(id, pipeline.StatusPending, t0), nil
		},
	}
	fl := &MockFlows{
		RunningFunc: func(_ flows.Name) bool { return running },
		RunFunc: func(_ context.Context, _ flows.Name, _ runs.Trigger) (string, error) {
			started <- struct{}{}
			return "run1", nil
		},
	}
	return pl, fl
}

func TestDecideProposal(t *testing.T) {
	t.Run("approve starts apply when idle", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, false)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/decision", `{"decision":"approve"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"apply_started":true`)
		<-started
		call := fl.RunCalls()[0]
		assert.Equal(t, flows.ProposalApply, call.Flow)
		assert.Equal(t, runs.TriggerEvent, call.Trigger)
		assert.Equal(t, "ui", pl.DecideCalls()[0].Req.Actor)
		assert.Equal(t, "approve", pl.DecideCalls()[0].Req.Decision)
	})

	t.Run("approve does not start apply when running", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, true)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/decision", `{"decision":"approve"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"apply_started":false`)
		assert.Empty(t, fl.RunCalls())
	})

	t.Run("reject passes reason and never starts apply", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, false)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/decision", `{"decision":"reject","reason":"nope"}`)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"apply_started":false`)
		assert.Equal(t, "nope", pl.DecideCalls()[0].Req.Reason)
		assert.Empty(t, fl.RunCalls())
	})

	t.Run("invalid decision is 422", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, false)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/decision", `{"decision":"maybe"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("conflict from pipeline is 409", func(t *testing.T) {
		pl := &MockPipeline{DecideFunc: func(_ context.Context, _ string, _ client.DecideRequest) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, domain.Error(domain.ErrConflict, "already decided")
		}}
		rec := do(t, New(Deps{Pipeline: pl, Flows: &MockFlows{}}), http.MethodPost, "/api/proposals/p1/decision", `{"decision":"approve"}`)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})
}

func TestRetryProposal(t *testing.T) {
	t.Run("starts apply when idle", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, false)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/retry", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"apply_started":true`)
		<-started
		assert.Equal(t, "ui", pl.RetryCalls()[0].Actor)
	})

	t.Run("does not start apply when running", func(t *testing.T) {
		started := make(chan struct{}, 1)
		pl, fl := decisionFixtures(started, true)
		rec := do(t, New(Deps{Pipeline: pl, Flows: fl}), http.MethodPost, "/api/proposals/p1/retry", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"apply_started":false`)
		assert.Empty(t, fl.RunCalls())
	})

	t.Run("upstream error is 502", func(t *testing.T) {
		pl := &MockPipeline{RetryFunc: func(_ context.Context, _, _ string) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, domain.Error(domain.ErrUpstream, "down")
		}}
		rec := do(t, New(Deps{Pipeline: pl, Flows: &MockFlows{}}), http.MethodPost, "/api/proposals/p1/retry", "")
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func chatFixtures(reply string) (*MockPipeline, *MockSettings, *MockLLM) {
	pl := &MockPipeline{GetFunc: func(_ context.Context, id string) (pipeline.ProposalDetail, error) {
		p := testProposal(id, pipeline.StatusPending, t0)
		p.Files = append(p.Files, pipeline.File{TargetPath: skillARefPath, Content: "ref\n"})
		return pipeline.ProposalDetail{Proposal: p}, nil
	}}
	st := &MockSettings{PromptFunc: func(_ context.Context, _ string) (string, error) { return "SYSTEM", nil }}
	lm := &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) { return reply, nil }}
	return pl, st, lm
}

func deletionFixtures() *MockPipeline {
	return &MockPipeline{
		GetFunc: func(_ context.Context, id string) (pipeline.ProposalDetail, error) {
			p := testProposal(id, pipeline.StatusPending, t0)
			p.Files = append(p.Files, pipeline.File{TargetPath: skillBPath, Delete: true})
			return pipeline.ProposalDetail{Proposal: p}, nil
		},
		ReviseFunc: func(_ context.Context, id string, _ client.ReviseRequest) (pipeline.Proposal, error) {
			return testProposal(id, pipeline.StatusPending, t0), nil
		},
	}
}

func TestChatProposal(t *testing.T) {
	t.Run("lists a deleted file without content", func(t *testing.T) {
		_, st, lm := chatFixtures("hello")
		rec := do(t, New(Deps{Pipeline: deletionFixtures(), Settings: st, LLM: lm}), http.MethodPost, "/api/proposals/p1/chat", `{"message":"now?","model":"opus","history":[]}`)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, lm.RunCalls(), 1)
		assert.Contains(t, lm.RunCalls()[0].Req.Prompt, "--- "+skillAPath+" ---\nold\n\n--- "+skillBPath+" (deleted by this proposal) ---\n\n=== conversation ===")
	})

	t.Run("assembles the prompt exactly", func(t *testing.T) {
		pl, st, lm := chatFixtures("hello")
		body := `{"message":"now?","model":"opus","history":[{"role":"user","content":"hi"},{"role":"assistant","content":"yo"}]}`
		rec := do(t, New(Deps{Pipeline: pl, Settings: st, LLM: lm}), http.MethodPost, "/api/proposals/p1/chat", body)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"reply":"hello"}`, rec.Body.String())
		want := "SYSTEM\n\n=== staged files ===\n--- " + skillAPath + " ---\nold\n\n--- " + skillARefPath + " ---\nref\n\n\n=== conversation ===\n[user]\nhi\n[assistant]\nyo\n[user]\nnow?\n\n[assistant]"
		require.Len(t, lm.RunCalls(), 1)
		assert.Equal(t, want, lm.RunCalls()[0].Req.Prompt)
		assert.Equal(t, "opus", lm.RunCalls()[0].Req.Model)
		assert.Equal(t, "proposal-chat", st.PromptCalls()[0].Name)
	})

	t.Run("invalid model is 422", func(t *testing.T) {
		pl, st, lm := chatFixtures("x")
		rec := do(t, New(Deps{Pipeline: pl, Settings: st, LLM: lm}), http.MethodPost, "/api/proposals/p1/chat", `{"message":"m","model":"gpt","history":[]}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("empty message is 422", func(t *testing.T) {
		pl, st, lm := chatFixtures("x")
		rec := do(t, New(Deps{Pipeline: pl, Settings: st, LLM: lm}), http.MethodPost, "/api/proposals/p1/chat", `{"message":"","model":"haiku","history":[]}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("proposal without files is 422", func(t *testing.T) {
		pl := &MockPipeline{GetFunc: func(_ context.Context, id string) (pipeline.ProposalDetail, error) {
			return pipeline.ProposalDetail{Proposal: pipeline.Proposal{ID: id}}, nil
		}}
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/chat", `{"message":"m","model":"haiku","history":[]}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("llm upstream error is 502", func(t *testing.T) {
		pl, st, _ := chatFixtures("x")
		lm := &MockLLM{RunFunc: func(_ context.Context, _ llm.Request) (string, error) {
			return "", domain.Error(domain.ErrUpstream, "claude failed")
		}}
		rec := do(t, New(Deps{Pipeline: pl, Settings: st, LLM: lm}), http.MethodPost, "/api/proposals/p1/chat", `{"message":"m","model":"haiku","history":[]}`)
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}

func TestReviseProposal(t *testing.T) {
	revisePipeline := func() *MockPipeline {
		pl, _, _ := chatFixtures("")
		pl.ReviseFunc = func(_ context.Context, id string, _ client.ReviseRequest) (pipeline.Proposal, error) {
			return testProposal(id, pipeline.StatusPending, t0), nil
		}
		return pl
	}

	t.Run("applies known targets and ignores unknown", func(t *testing.T) {
		pl := revisePipeline()
		reply := "text\n===FILE: " + skillAPath + "===\nnew body\n===END===\n===FILE: " + skillZzzPath + "===\nother\n===END===\n"
		payload, err := json.Marshal(map[string]string{"reply": reply})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Applied []string `json:"applied"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, []string{skillAPath}, body.Applied)
		call := pl.ReviseCalls()[0]
		assert.Equal(t, "ui", call.Req.Actor)
		assert.Equal(t, []pipeline.File{
			{TargetPath: skillAPath, Content: "new body\n"},
			{TargetPath: skillARefPath, Content: "ref\n"},
		}, call.Req.Files)
	})

	t.Run("a block for a deleted file is ignored and the deletion passes through", func(t *testing.T) {
		pl := deletionFixtures()
		reply := "===FILE: " + skillAPath + "===\nnew body\n===END===\n===FILE: " + skillBPath + "===\nback\n===END===\n"
		payload, err := json.Marshal(map[string]string{"reply": reply})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Applied []string `json:"applied"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, []string{skillAPath}, body.Applied)
		assert.Equal(t, []pipeline.File{
			{TargetPath: skillAPath, Content: "new body\n"},
			{TargetPath: skillBPath, Delete: true},
		}, pl.ReviseCalls()[0].Req.Files)
	})

	t.Run("new file in same skill group is applied and appended", func(t *testing.T) {
		pl := revisePipeline()
		payload, err := json.Marshal(map[string]string{"reply": "===FILE: " + skillAExtraPath + "===\nx\n===END===\n"})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		require.Equal(t, http.StatusOK, rec.Code)
		files := pl.ReviseCalls()[0].Req.Files
		require.Len(t, files, 3)
		assert.Equal(t, pipeline.File{TargetPath: skillAExtraPath, Content: "x\n"}, files[2])
	})

	t.Run("new file in another skill group is ignored", func(t *testing.T) {
		pl := revisePipeline()
		payload, err := json.Marshal(map[string]string{"reply": "===FILE: " + skillBPath + "===\nx\n===END===\n"})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, pl.ReviseCalls())
	})

	t.Run("new non-skill file is ignored", func(t *testing.T) {
		pl := revisePipeline()
		payload, err := json.Marshal(map[string]string{"reply": "===FILE: global/rules/a.md===\nx\n===END===\n"})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, pl.ReviseCalls())
	})

	t.Run("no applicable block is 422", func(t *testing.T) {
		pl := revisePipeline()
		payload, err := json.Marshal(map[string]string{"reply": "===FILE: unknown.md===\nx\n===END===\n"})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Empty(t, pl.ReviseCalls())
	})

	t.Run("reply without blocks is 422", func(t *testing.T) {
		pl := revisePipeline()
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", `{"reply":"just words"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("unterminated block is 422", func(t *testing.T) {
		pl := revisePipeline()
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", `{"reply":"===FILE: `+skillAPath+`===\nx"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	})

	t.Run("upstream error on revise is 502", func(t *testing.T) {
		pl := revisePipeline()
		pl.ReviseFunc = func(_ context.Context, _ string, _ client.ReviseRequest) (pipeline.Proposal, error) {
			return pipeline.Proposal{}, domain.Error(domain.ErrUpstream, "down")
		}
		payload, err := json.Marshal(map[string]string{"reply": "===FILE: " + skillAPath + "===\nn\n===END===\n"})
		require.NoError(t, err)
		rec := do(t, New(Deps{Pipeline: pl}), http.MethodPost, "/api/proposals/p1/revision", string(payload))
		assert.Equal(t, http.StatusBadGateway, rec.Code)
	})
}
