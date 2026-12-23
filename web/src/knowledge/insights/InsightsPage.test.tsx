import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import type { GraphReport } from "../../types";
import { testRender } from "../../ui/testRender";
import { InsightsPage } from "./InsightsPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getGraphReport: vi.fn(),
}));

const report = (overrides: Partial<GraphReport> = {}): GraphReport => ({
  built_from: "abc",
  generated_at: "2026-11-06T10:00:00Z",
  counts: {
    nodes: 10,
    edges: 12,
    broken_links: 1,
    orphans: 12,
    promotion: 1,
    forget_candidates: 1,
    topics: 2,
    untopiced: 4,
    roots: 1,
    max_depth: 1,
  },
  hubs: [
    { id: "global/rules/go.md", name: "go rules", project: "", kind: "rule", in_degree: 5, linking_projects: 3, promotion_candidate: true },
    { id: "global/rules/py.md", name: "py rules", project: "", kind: "rule", in_degree: 4, linking_projects: 1, promotion_candidate: false },
  ],
  promotion_candidates: [
    { id: "global/rules/go.md", name: "go rules", project: "", kind: "rule", in_degree: 5, linking_projects: 3, promotion_candidate: true },
  ],
  orphans: Array.from({ length: 12 }, (_, index) => ({
    id: `o${String(index)}.md`,
    name: `orphan ${String(index)}`,
    project: "HOME-beta",
    kind: "memory" as const,
  })),
  forget_candidates: [{ id: "f.md", name: "old note", project: "HOME-beta", kind: "memory" }],
  usage_since: "2026-09-07",
  broken_links: [{ source: "projects/alpha/a.md", target: "missing.md" }],
  topics: [
    { id: "topics/testing.md", slug: "testing", description: "How we test", parent: "", members: 5, depth: 0, total: 7, children: 1 },
    { id: "topics/unit.md", slug: "unit-tests", description: "Unit style", parent: "testing", members: 2, depth: 1, total: 2, children: 0 },
  ],
  untopiced: [{ project: "HOME-alpha", count: 4 }],
  ...overrides,
});

const section = (name: string): HTMLElement => screen.getByRole("region", { name });

describe("InsightsPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getGraphReport).mockResolvedValue(report());
  });

  it("lists every section with its count and the usage window", async () => {
    testRender(<InsightsPage />);
    expect(await screen.findByText("Usage figures cover 2026-09-07 until now.")).toBeInTheDocument();
    expect(section("Broken links")).toHaveTextContent("Missing: missing.md");
    expect(section("Candidates to forget")).toHaveTextContent("old note");
    expect(section("Files without a topic")).toHaveTextContent("alpha");
    expect(section("Files without a topic")).toHaveTextContent("4 notes");
    expect(section("Topics")).toHaveTextContent("5 own entries · 7 including sub-topics");
    expect(section("Most linked files")).toHaveTextContent("5 incoming links");
    expect(within(section("Most linked files")).getAllByText("Global rule candidate")).toHaveLength(1);
    expect(section("Candidates for a global rule")).toHaveTextContent("go rules");
    expect(section("Candidates for a global rule")).not.toHaveTextContent("py rules");
    expect(within(section("Most linked files")).queryByText("2")).toBeNull();
  });

  it("links rows to Files and Network", async () => {
    testRender(<InsightsPage />);
    expect(await screen.findByRole("link", { name: "Open a.md in Files" })).toHaveAttribute(
      "href",
      "#/knowledge/files/projects%2Falpha%2Fa.md",
    );
    expect(screen.getByRole("link", { name: "Show old note in Network" })).toHaveAttribute(
      "href",
      "#/knowledge/network/f.md",
    );
  });

  it("collapses long lists to ten rows", async () => {
    const user = userEvent.setup();
    testRender(<InsightsPage />);
    await screen.findByText("orphan 9");
    expect(screen.queryByText("orphan 10")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Show all 12" }));
    expect(screen.getByText("orphan 11")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show fewer" }));
    expect(screen.queryByText("orphan 11")).toBeNull();
  });

  it("says when the server sent only the first rows", async () => {
    const full = report();
    vi.mocked(api.getGraphReport).mockResolvedValue({ ...full, counts: { ...full.counts, forget_candidates: 200 } });
    testRender(<InsightsPage />);
    expect(await screen.findByText("First 1 of 200")).toBeInTheDocument();
    expect(section("Files without a topic")).not.toHaveTextContent("First");
  });

  it("keeps the report and says so when a refresh fails", async () => {
    const user = userEvent.setup();
    testRender(<InsightsPage />);
    await screen.findByText("orphan 9");
    vi.mocked(api.getGraphReport).mockRejectedValueOnce(new Error("offline"));
    await user.click(screen.getByRole("button", { name: "Refresh" }));
    expect(await screen.findByText(/offline/)).toBeInTheDocument();
    expect(screen.getByText("orphan 9")).toBeInTheDocument();
  });

  it("explains empty sections and missing usage data", async () => {
    const empty = report({ forget_candidates: [], broken_links: [] });
    delete empty.usage_since;
    vi.mocked(api.getGraphReport).mockResolvedValue(empty);
    testRender(<InsightsPage />);
    expect(await screen.findByText("No usage data yet, so nothing can be judged unused.")).toBeInTheDocument();
    expect(section("Candidates to forget")).toHaveTextContent("No usage data yet.");
    expect(section("Broken links")).toHaveTextContent("No broken links.");
  });

  it("says there is nothing to forget when usage exists", async () => {
    vi.mocked(api.getGraphReport).mockResolvedValue(report({ forget_candidates: [] }));
    testRender(<InsightsPage />);
    expect(await screen.findByText("Nothing to forget.")).toBeInTheDocument();
  });

  it("shows the load error, retries and refreshes", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getGraphReport).mockRejectedValueOnce(new Error("boom"));
    testRender(<InsightsPage />);
    expect(await screen.findByText("boom")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Retry" }));
    await user.click(await screen.findByRole("button", { name: "Refresh" }));
    expect(api.getGraphReport).toHaveBeenCalledTimes(3);
  });
});
