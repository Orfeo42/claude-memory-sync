import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  decideHabitCase,
  decideHabitSuggestion,
  getHabitSuggestion,
  listHabitSuggestions,
  deleteHabitCase,
  decideProposal,
  listHabitCases,
  listHabits,
  saveHabit,
  listExtracts,
  listRepeats,
  getRepeat,
  dismissRepeat,
  restoreRepeat,
  listExtractEntries,
  getExtract,
  deleteExtractProject,
  deleteExtract,
  getFootprint,
  getGraph,
  getGraphNode,
  getGraphReport,
  getNeighbourhood,
  getOverview,
  getPrompt,
  getRun,
  getSettings,
  issueMachineToken,
  listChanges,
  listFlows,
  listChatPrompts,
  listProposals,
  listRuns,
  revokeMachineAccess,
  runFlow,
  saveToken,
  savePrompt,
  searchGraph,
  undoChange,
} from "./api";
import { makeGraph, makeNodeDetail, makeReport } from "./graphData";
import {
  makeChange,
  makeExtractDetail,
  makeRepeatDetail,
  makeRepeatList,
  makeRepeatPlace,
  makeExtractEntry,
  makeExtractList,
  makeFlow,
  makeHabit,
  makeHabitCase,
  makeHabitList,
  makeHabitSuggestion,
  makeProposal,
  makeRun,
  makeStep,
} from "./testData";

const fetchMock = vi.fn<typeof fetch>();

const json = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const lastCall = (): { url: string; init: RequestInit } => {
  const call = fetchMock.mock.calls.at(-1);
  if (call === undefined || typeof call[0] !== "string") {
    throw new Error("fetch was not called with a string url");
  }
  return { url: call[0], init: call[1] ?? {} };
};

describe("api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  describe("response guards", () => {
    it("accepts a valid proposals list", async () => {
      fetchMock.mockResolvedValue(json({ proposals: [makeProposal()] }));
      const proposals = await listProposals();
      expect(proposals).toHaveLength(1);
      expect(lastCall().url).toBe("/api/proposals");
    });

    it("sends the proposal status filter", async () => {
      fetchMock.mockResolvedValue(json({ proposals: [] }));
      await listProposals("rejected");
      expect(lastCall().url).toBe("/api/proposals?status=rejected");
    });

    it("rejects a bare array instead of a wrapped list", async () => {
      fetchMock.mockResolvedValue(json([makeProposal()]));
      await expect(listProposals()).rejects.toThrow("Malformed proposals");
    });

    it("rejects a proposal with an unknown status", async () => {
      fetchMock.mockResolvedValue(
        json({ proposals: [{ ...makeProposal(), status: "weird" }] }),
      );
      await expect(listProposals()).rejects.toBeInstanceOf(ApiError);
    });

    it("accepts a deleted file and rejects a non-boolean delete", async () => {
      const file = { target_path: "global/skills/b/SKILL.md", content: "" };
      fetchMock.mockResolvedValue(
        json({
          proposals: [
            { ...makeProposal(), files: [{ ...file, delete: true }] },
          ],
        }),
      );
      expect(await listProposals()).toHaveLength(1);
      fetchMock.mockResolvedValue(
        json({
          proposals: [
            { ...makeProposal(), files: [{ ...file, delete: "yes" }] },
          ],
        }),
      );
      await expect(listProposals()).rejects.toBeInstanceOf(ApiError);
    });

    it("accepts a reason and a note and rejects non-string ones", async () => {
      const file = { target_path: "global/skills/b/SKILL.md", content: "" };
      fetchMock.mockResolvedValue(
        json({
          proposals: [
            {
              ...makeProposal(),
              reason: "Merge `beta` into `alpha`.",
              files: [{ ...file, note: "merged into `alpha`" }],
            },
          ],
        }),
      );
      expect(await listProposals()).toHaveLength(1);
      fetchMock.mockResolvedValue(
        json({ proposals: [{ ...makeProposal(), reason: 5 }] }),
      );
      await expect(listProposals()).rejects.toBeInstanceOf(ApiError);
      fetchMock.mockResolvedValue(
        json({
          proposals: [{ ...makeProposal(), files: [{ ...file, note: 5 }] }],
        }),
      );
      await expect(listProposals()).rejects.toBeInstanceOf(ApiError);
    });

    it("rejects a listed proposal without its file counts", async () => {
      const { file_count: fileCount, ...uncounted } = makeProposal();
      fetchMock.mockResolvedValue(json({ proposals: [uncounted] }));
      expect(fileCount).toBe(1);
      await expect(listProposals()).rejects.toThrow("Malformed proposals");
    });

    it("accepts a decision result whose proposal has no file counts", async () => {
      const { file_count: fileCount, deleted_count: deletedCount, ...record } = makeProposal();
      fetchMock.mockResolvedValue(json({ proposal: record, apply_started: false }));
      await expect(decideProposal("p1", "approve", "")).resolves.toMatchObject({ apply_started: false });
      expect([fileCount, deletedCount]).toEqual([1, 0]);
    });

    it("rejects a decision result without apply_started", async () => {
      fetchMock.mockResolvedValue(json({ proposal: makeProposal() }));
      await expect(decideProposal("p1", "approve", "")).rejects.toThrow(
        "Malformed decision",
      );
    });

    it("rejects flows with a wrong field type", async () => {
      fetchMock.mockResolvedValue(
        json({ flows: [{ ...makeFlow(), running: "yes" }] }),
      );
      await expect(listFlows()).rejects.toThrow("Malformed flows");
    });

    it("rejects a run detail whose steps are malformed", async () => {
      fetchMock.mockResolvedValue(
        json({ run: makeRun(), steps: [{ ...makeStep(), status: "bogus" }], changes: [] }),
      );
      await expect(getRun("run-1")).rejects.toThrow("Malformed run");
    });

    it("rejects settings with an unknown param kind", async () => {
      fetchMock.mockResolvedValue(
        json({
          params: [
            {
              key: "k",
              value: "v",
              default: "v",
              kind: "float",
              description: "d",
              overridden: false,
            },
          ],
          token: { set: false, updated_at: null },
        }),
      );
      await expect(getSettings()).rejects.toThrow("Malformed settings");
    });

    it("rejects a prompt without the warnings list", async () => {
      fetchMock.mockResolvedValue(
        json({
          name: "intake-judge",
          content: "c",
          default: "d",
          overridden: false,
          updated_at: null,
        }),
      );
      await expect(getPrompt("intake-judge")).rejects.toThrow("Malformed prompt");
    });

    it("rejects a footprint missing the global block", async () => {
      fetchMock.mockResolvedValue(
        json({
          generated_at: "2026-11-06T10:00:00Z",
          projects: [],
        }),
      );
      await expect(getFootprint()).rejects.toThrow("Malformed footprint");
    });

    it("accepts a footprint with rule lists and rejects a rule without a path", async () => {
      const rule = { path: "knowledge/rules/a.md", name: "a", bytes: 3 };
      const footprint = (scoped: object): object => ({
        generated_at: "2026-11-06T10:00:00Z",
        projects: [],
        global: {
          instructions_bytes: 1,
          rules_unconditional_bytes: 3,
          rules_scoped_bytes: 3,
          skills: 0,
          unconditional_rules: [rule],
          scoped_rules: [scoped],
        },
        usage_window_days: 30,
        usage_since: "",
      });
      fetchMock.mockResolvedValue(json(footprint({ ...rule, applies_to: ["**/*.ts"] })));
      await expect(getFootprint()).resolves.toBeDefined();
      fetchMock.mockResolvedValue(json(footprint({ name: "a", bytes: 3 })));
      await expect(getFootprint()).rejects.toThrow("Malformed footprint");
    });

    it("rejects a non-JSON success body", async () => {
      fetchMock.mockResolvedValue(new Response("<html>", { status: 200 }));
      await expect(listFlows()).rejects.toThrow("Malformed response");
    });
  });

  describe("errors", () => {
    it("surfaces the problem detail", async () => {
      fetchMock.mockResolvedValue(
        json(
          { title: "Conflict", status: 409, detail: "flow is running" },
          409,
        ),
      );
      const error = await runFlow("intake").catch((caught: unknown) => caught);
      expect(error).toBeInstanceOf(ApiError);
      expect(error).toMatchObject({ message: "flow is running", status: 409 });
    });

    it("falls back to the problem title", async () => {
      fetchMock.mockResolvedValue(
        json({ title: "Bad Request", status: 400 }, 400),
      );
      await expect(savePrompt("p", "x")).rejects.toThrow("Bad Request");
    });

    it("falls back to the status when the error body is not a problem", async () => {
      fetchMock.mockResolvedValue(new Response("oops", { status: 500 }));
      await expect(listFlows()).rejects.toThrow("Request failed (500)");
    });

    it.each([
      ["a problem", new Response(JSON.stringify({ detail: "no token" }), { status: 401 })],
      ["plain text", new Response("Unauthorized", { status: 401 })],
      ["an empty body", new Response(null, { status: 401 })],
    ])("says the session has ended on a 401 with %s when a reload just failed to help", async (_, response) => {
      window.sessionStorage.setItem("session:reloaded", String(Date.now()));
      fetchMock.mockImplementation((url) =>
        Promise.resolve(url === "/oauth2/auth" ? new Response(null, { status: 401 }) : response),
      );
      const error = await listFlows().catch((caught: unknown) => caught);
      window.sessionStorage.clear();
      expect(error).toBeInstanceOf(ApiError);
      expect(error).toMatchObject({
        message: "Your session has ended. Log in again in a new tab, then retry here: reloading loses unsaved changes.",
        status: 401,
      });
    });

    it("uses the problem message on a 401 while the proxy session is valid", async () => {
      fetchMock.mockImplementation((url) =>
        Promise.resolve(url === "/oauth2/auth" ? new Response(null, { status: 202 }) : json({ detail: "no token" }, 401)),
      );
      await expect(listFlows()).rejects.toMatchObject({ message: "no token", status: 401 });
    });

    it("reports a network failure", async () => {
      fetchMock.mockRejectedValue(new TypeError("failed to fetch"));
      await expect(listFlows()).rejects.toThrow("Network error");
    });
  });

  describe("requests", () => {
    it("lists the chat prompts", async () => {
      fetchMock.mockResolvedValue(json({ prompts: [] }));
      await listChatPrompts();
      expect(lastCall().url).toBe("/api/prompts?used_by=chat");
    });

    it("posts the decision body", async () => {
      fetchMock.mockResolvedValue(
        json({ proposal: makeProposal(), apply_started: true }),
      );
      const result = await decideProposal("p1", "reject", "no");
      expect(result.apply_started).toBe(true);
      const { url, init } = lastCall();
      expect(url).toBe("/api/proposals/p1/decision");
      expect(init.method).toBe("POST");
      expect(init.body).toBe(
        JSON.stringify({ decision: "reject", reason: "no" }),
      );
    });

    it("omits an empty reason", async () => {
      fetchMock.mockResolvedValue(
        json({ proposal: makeProposal(), apply_started: false }),
      );
      await decideProposal("p1", "approve", "");
      expect(lastCall().init.body).toBe(
        JSON.stringify({ decision: "approve" }),
      );
    });

    it("builds the runs query string", async () => {
      fetchMock.mockResolvedValue(json({ runs: [] }));
      await listRuns({
        flow: "intake",
        status: "failed",
        before: "t",
        limit: 10,
      });
      expect(lastCall().url).toBe(
        "/api/runs?flow=intake&status=failed&before=t&limit=10",
      );
    });

    it("sends the token only in the request body", async () => {
      fetchMock.mockResolvedValue(json({ set: true, updated_at: null }));
      await saveToken("secret-token");
      const { url, init } = lastCall();
      expect(url).toBe("/api/settings/token");
      expect(url).not.toContain("secret-token");
      expect(init.method).toBe("PUT");
      expect(init.body).toBe(JSON.stringify({ token: "secret-token" }));
    });

    it("posts the machine name in the body to issue a token", async () => {
      fetchMock.mockResolvedValue(
        json({
          access: {
            id: "9f0c",
            created_at: "2026-12-01T08:00:00Z",
            rotated_at: null,
            revoked_at: null,
          },
          token: "cms_test-token",
        }),
      );
      const result = await issueMachineToken("alpha-pc");
      expect(result.token).toBe("cms_test-token");
      const { url, init } = lastCall();
      expect(url).toBe("/api/sync/machines/token");
      expect(init.method).toBe("POST");
      expect(init.body).toBe(JSON.stringify({ name: "alpha-pc" }));
    });

    it("rejects a malformed issued token response", async () => {
      fetchMock.mockResolvedValue(json({ token: "cms_test-token" }));
      await expect(issueMachineToken("alpha-pc")).rejects.toThrow("Malformed");
    });

    it("deletes the access by id and accepts an empty response", async () => {
      fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
      await expect(revokeMachineAccess("9f0c")).resolves.toBeUndefined();
      const { url, init } = lastCall();
      expect(url).toBe("/api/sync/machines/access/9f0c");
      expect(init.method).toBe("DELETE");
    });

    it("encodes path parameters", async () => {
      fetchMock.mockResolvedValue(json({ flow: "a b" }, 202));
      await runFlow("a b");
      expect(lastCall().url).toBe("/api/flows/a%20b/run");
    });
  });
});

describe("graph api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const empty = {
    project: "",
    kinds: [],
    type: "",
    orphans: false,
    broken: false,
    projects: false,
  };

  it("omits empty filters", async () => {
    fetchMock.mockResolvedValue(json(makeGraph()));
    await getGraph(empty);
    expect(lastCall().url).toBe("/api/graph");
  });

  it("sends only the set filters", async () => {
    fetchMock.mockResolvedValue(json(makeGraph()));
    await getGraph({
      project: "alpha",
      kinds: ["rule", "skill"],
      type: "",
      orphans: true,
      broken: false,
      projects: false,
    });
    expect(lastCall().url).toBe(
      "/api/graph?project=alpha&kind=rule%2Cskill&orphans=true",
    );
  });

  it("sends the projects flag when set", async () => {
    fetchMock.mockResolvedValue(json(makeGraph()));
    await getGraph({ ...empty, projects: true });
    expect(lastCall().url).toBe("/api/graph?projects=true");
  });

  it("rejects a malformed graph", async () => {
    fetchMock.mockResolvedValue(json({ nodes: 1 }));
    await expect(getGraph(empty)).rejects.toThrow("Malformed graph");
  });

  it("encodes the node id", async () => {
    fetchMock.mockResolvedValue(json(makeNodeDetail()));
    await getGraphNode("projects/a b/x.md");
    expect(lastCall().url).toBe("/api/graph/node?id=projects%2Fa%20b%2Fx.md");
  });

  it("fetches the report", async () => {
    fetchMock.mockResolvedValue(json(makeReport()));
    await getGraphReport();
    expect(lastCall().url).toBe("/api/graph/report");
  });
});

describe("changes api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists changes without a query", async () => {
    fetchMock.mockResolvedValue(json({ changes: [makeChange()] }));
    const changes = await listChanges({});
    expect(changes).toHaveLength(1);
    expect(lastCall().url).toBe("/api/changes");
  });

  it("maps the query to url parameters", async () => {
    fetchMock.mockResolvedValue(json({ changes: [] }));
    await listChanges({ runId: "r 1", undone: false, limit: 20 });
    expect(lastCall().url).toBe(
      "/api/changes?run_id=r+1&undone=false&limit=20",
    );
  });

  it("lists changes of a flow before a time", async () => {
    fetchMock.mockResolvedValue(json({ changes: [] }));
    await listChanges({ flow: "dream", before: "2026-11-02T09:00:00.123456+01:00" });
    expect(lastCall().url).toBe(
      "/api/changes?flow=dream&before=2026-11-02T09%3A00%3A00.123456%2B01%3A00",
    );
  });

  it("accepts a change with undone fields", async () => {
    fetchMock.mockResolvedValue(
      json({
        changes: [
          makeChange({ undone_at: "2026-11-03T09:00:00Z", undo_sha: "ab" }),
        ],
      }),
    );
    const changes = await listChanges({ undone: true });
    expect(changes[0]?.undo_sha).toBe("ab");
  });

  it("rejects a change with an unknown kind", async () => {
    fetchMock.mockResolvedValue(
      json({ changes: [{ ...makeChange(), kind: "weird" }] }),
    );
    await expect(listChanges({})).rejects.toThrow("Malformed changes");
  });

  it("posts the undo and encodes the id", async () => {
    fetchMock.mockResolvedValue(json(makeChange({ id: "a b" })));
    const change = await undoChange("a b");
    expect(change.id).toBe("a b");
    const { url, init } = lastCall();
    expect(url).toBe("/api/changes/a%20b/undo");
    expect(init.method).toBe("POST");
  });

  it("surfaces the conflict message", async () => {
    fetchMock.mockResolvedValue(
      json(
        { title: "Conflict", detail: "revert conflicts with later edits" },
        409,
      ),
    );
    await expect(undoChange("c1")).rejects.toMatchObject({
      status: 409,
      message: "revert conflicts with later edits",
    });
  });
});

describe("redesign endpoints", () => {
  const overview = {
    generated_at: "2026-11-06T10:00:00Z",
    attention: {
      pending_proposals: 1,
      pending_habit_suggestions: 0,
      failed_runs: [makeRun()],
      held_files: [{ machine: "a", path: "b", reason: "c" }],
      machines_without_token: ["a"],
      broken_links: 0,
      total: 2,
    },
    flows: [{ name: "dream", running: false, last_run: null, next_run: null }],
    machines: [
      { name: "a", last_push: null, conflict: "local", active_token: true, held_files: 0 },
    ],
    store: { files: 1, topics: 0, projects: 1, bytes: 2, always_loaded_bytes: 1 },
    latest_changes: [makeChange()],
  };

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads the overview", async () => {
    fetchMock.mockResolvedValue(json(overview));
    await expect(getOverview()).resolves.toEqual(overview);
    expect(lastCall().url).toBe("/api/overview");
  });

  it("rejects a malformed overview", async () => {
    fetchMock.mockResolvedValue(json({ ...overview, store: {} }));
    await expect(getOverview()).rejects.toThrow("Malformed overview");
  });

  it("posts a graph search", async () => {
    fetchMock.mockResolvedValue(json({ total: 0, projects: [], nodes: [] }));
    await searchGraph({ text: "go", kinds: ["rule"], sort: "uses", limit: 20 });
    const { url, init } = lastCall();
    expect(url).toBe("/api/graph/search");
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"text":"go","kinds":["rule"],"sort":"uses","limit":20}');
  });

  it("reads a neighbourhood", async () => {
    fetchMock.mockResolvedValue(json(makeGraph()));
    await getNeighbourhood("topics/a b.md", 2);
    expect(lastCall().url).toBe("/api/graph/neighbourhood?id=topics%2Fa%20b.md&depth=2");
  });

  it("sends edge kinds and hides idle runs", async () => {
    fetchMock.mockResolvedValue(json(makeGraph()));
    await getGraph({
      project: "",
      kinds: [],
      type: "",
      orphans: false,
      broken: false,
      projects: false,
      edgeKinds: ["link", "topic"],
    });
    expect(lastCall().url).toBe("/api/graph?edge_kinds=link%2Ctopic");
    fetchMock.mockResolvedValue(json({ runs: [] }));
    await listRuns({ hideIdle: true });
    expect(lastCall().url).toBe("/api/runs?hide_idle=true");
  });
});

describe("extracts api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists sessions with filters and paging", async () => {
    fetchMock.mockResolvedValue(json(makeExtractList()));
    await expect(
      listExtracts({ machine: "alpha-pc", project: "HOME-alpha-project", offset: 50, limit: 50 }),
    ).resolves.toEqual(makeExtractList());
    expect(lastCall().url).toBe(
      "/api/extracts?machine=alpha-pc&project=HOME-alpha-project&offset=50&limit=50",
    );
  });

  it("rejects a malformed session list", async () => {
    fetchMock.mockResolvedValue(json({ ...makeExtractList(), machines: [1] }));
    await expect(listExtracts({ offset: 0, limit: 50 })).rejects.toThrow("Malformed sessions");
  });

  it("reads a session and encodes the id", async () => {
    fetchMock.mockResolvedValue(json(makeExtractDetail()));
    await expect(getExtract("a b")).resolves.toEqual(makeExtractDetail());
    expect(lastCall().url).toBe("/api/extracts/a%20b");
  });

  it("rejects a session without logs", async () => {
    fetchMock.mockResolvedValue(json({ ...makeExtractDetail(), logs: null }));
    await expect(getExtract("x1")).rejects.toThrow("Malformed session detail");
  });

  it("rejects a session without a tool", async () => {
    fetchMock.mockResolvedValue(json({ ...makeExtractDetail(), tool: undefined }));
    await expect(getExtract("x1")).rejects.toThrow("Malformed session detail");
  });

  it("reads a failed entry", async () => {
    const page = { entries: [makeExtractEntry({ failed: true })], total: 1 };
    fetchMock.mockResolvedValue(json(page));
    await expect(
      listExtractEntries("x1", { log: "main", offset: 0, limit: 100 }),
    ).resolves.toEqual(page);
  });

  it("reads entries of a log", async () => {
    const page = { entries: [makeExtractEntry({ cut: 12 })], total: 1 };
    fetchMock.mockResolvedValue(json(page));
    await expect(
      listExtractEntries("x1", { log: "agent-1", offset: 0, limit: 100 }),
    ).resolves.toEqual(page);
    expect(lastCall().url).toBe("/api/extracts/x1/entries?log=agent-1&offset=0&limit=100");
  });

  it("rejects an entry of an unknown kind", async () => {
    fetchMock.mockResolvedValue(
      json({ entries: [{ ...makeExtractEntry(), kind: "weird" }], total: 1 }),
    );
    await expect(
      listExtractEntries("x1", { log: "main", offset: 0, limit: 100 }),
    ).rejects.toThrow("Malformed session entries");
  });

  it("deletes a session", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await deleteExtract("x1");
    const { url, init } = lastCall();
    expect(url).toBe("/api/extracts/x1");
    expect(init.method).toBe("DELETE");
  });

  it("deletes the sessions of a project", async () => {
    fetchMock.mockResolvedValue(json({ deleted: 3 }));
    await expect(deleteExtractProject("HOME-alpha-project")).resolves.toBe(3);
    const { url, init } = lastCall();
    expect(url).toBe("/api/extracts/delete-project");
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"project":"HOME-alpha-project"}');
  });
});

describe("repeats api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists with filters and paging", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(makeRepeatList())));
    await expect(
      listRepeats({ kind: "error", project: "HOME-alpha-project", dismissed: true, offset: 50, limit: 50 }),
    ).resolves.toEqual(makeRepeatList());
    expect(lastCall().url).toBe(
      "/api/repeats?kind=error&project=HOME-alpha-project&dismissed=true&offset=50&limit=50",
    );
    await listRepeats({ dismissed: false, offset: 0, limit: 50 });
    expect(lastCall().url).toBe("/api/repeats?dismissed=false&offset=0&limit=50");
  });

  it("rejects a malformed list", async () => {
    fetchMock.mockResolvedValue(json({ ...makeRepeatList(), min_sessions: "3" }));
    await expect(listRepeats({ dismissed: false, offset: 0, limit: 50 })).rejects.toThrow(
      "Malformed repeats",
    );
  });

  it("reads one and encodes the id", async () => {
    fetchMock.mockResolvedValue(json(makeRepeatDetail()));
    await expect(getRepeat("a b")).resolves.toEqual(makeRepeatDetail());
    expect(lastCall().url).toBe("/api/repeats/a%20b");
  });

  it("rejects a malformed place", async () => {
    fetchMock.mockResolvedValue(
      json({ ...makeRepeatDetail(), places: [{ ...makeRepeatPlace(), entry: "1" }] }),
    );
    await expect(getRepeat("r1")).rejects.toThrow("Malformed repeat detail");
  });

  it("dismisses and restores", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(new Response(null, { status: 204 })));
    await dismissRepeat("r1");
    expect(lastCall().url).toBe("/api/repeats/r1/dismiss");
    expect(lastCall().init.method).toBe("POST");
    await restoreRepeat("r1");
    expect(lastCall().url).toBe("/api/repeats/r1/restore");
  });
});

describe("habits api", () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists the habits with their weeks", async () => {
    fetchMock.mockResolvedValue(json(makeHabitList()));
    await expect(listHabits(12)).resolves.toEqual(makeHabitList());
    expect(lastCall().url).toBe("/api/habits?weeks=12");
  });

  it("saves a habit", async () => {
    fetchMock.mockResolvedValue(json(makeHabit()));
    const text = { name: "n", definition: "d", instead: "i", signs: ["s"], not_this: [] };
    await expect(saveHabit("a b", text)).resolves.toEqual(makeHabit());
    expect(lastCall().url).toBe("/api/habits/a%20b");
    expect(lastCall().init.method).toBe("PUT");
    expect(lastCall().init.body).toBe(JSON.stringify(text));
  });

  it("lists cases with each filter", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ cases: [makeHabitCase()] })));
    await expect(
      listHabitCases({
        habitId: "h1",
        verdict: "counted",
        before: "2026-12-22T10:00:00Z",
        beforeId: "c1",
        limit: 20,
      }),
    ).resolves.toEqual([makeHabitCase()]);
    expect(lastCall().url).toBe(
      "/api/habit-cases?habit_id=h1&verdict=counted&before=2026-12-22T10%3A00%3A00Z&before_id=c1&limit=20",
    );
    await listHabitCases({ noHabit: true, verdict: "counted", limit: 20 });
    expect(lastCall().url).toBe("/api/habit-cases?no_habit=true&verdict=counted&limit=20");
    await listHabitCases({ verdict: "not_correction", limit: 20 });
    expect(lastCall().url).toBe("/api/habit-cases?verdict=not_correction&limit=20");
  });

  it("sends a decision", async () => {
    fetchMock.mockResolvedValue(json(makeHabitCase()));
    const decision = { habit_id: null, verdict: "not_correction" } as const;
    await expect(decideHabitCase("c1", decision)).resolves.toEqual(makeHabitCase());
    expect(lastCall().url).toBe("/api/habit-cases/c1/decision");
    expect(lastCall().init.method).toBe("POST");
    expect(lastCall().init.body).toBe(JSON.stringify(decision));
  });

  it("lists suggestions by status", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ suggestions: [makeHabitSuggestion()] })));
    await expect(listHabitSuggestions("pending")).resolves.toEqual([makeHabitSuggestion()]);
    expect(lastCall().url).toBe("/api/habit-suggestions?status=pending");
    await listHabitSuggestions("rejected");
    expect(lastCall().url).toBe("/api/habit-suggestions?status=rejected");
  });

  it("reads and decides a suggestion", async () => {
    const detail = { suggestion: makeHabitSuggestion(), habit: null, cases: [], habit_changed: false };
    fetchMock.mockResolvedValue(json(detail));
    await expect(getHabitSuggestion("a b")).resolves.toEqual(detail);
    expect(lastCall().url).toBe("/api/habit-suggestions/a%20b");
    fetchMock.mockResolvedValue(json(makeHabitSuggestion()));
    await expect(decideHabitSuggestion("s1", false, null, "no")).resolves.toEqual(makeHabitSuggestion());
    expect(lastCall().url).toBe("/api/habit-suggestions/s1/decide");
    expect(lastCall().init.method).toBe("POST");
    expect(lastCall().init.body).toBe(JSON.stringify({ approve: false, text: null, reason: "no" }));
  });

  it("rejects malformed suggestion answers", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({})));
    await expect(listHabitSuggestions("pending")).rejects.toThrow("Malformed habit suggestions");
    await expect(getHabitSuggestion("s1")).rejects.toThrow("Malformed habit suggestion");
    await expect(decideHabitSuggestion("s1", true, null, "")).rejects.toThrow(
      "Malformed habit suggestion decision",
    );
  });

  it("deletes a case", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await deleteHabitCase("c1");
    expect(lastCall().url).toBe("/api/habit-cases/c1");
    expect(lastCall().init.method).toBe("DELETE");
  });

  it("rejects malformed answers", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({})));
    await expect(listHabits(12)).rejects.toThrow("Malformed habits");
    await expect(saveHabit("h1", makeHabit())).rejects.toThrow("Malformed habit ");
    await expect(listHabitCases({ verdict: "counted", limit: 20 })).rejects.toThrow(
      "Malformed habit cases",
    );
    await expect(decideHabitCase("c1", { habit_id: null, verdict: "counted" })).rejects.toThrow(
      "Malformed habit case",
    );
  });
});
