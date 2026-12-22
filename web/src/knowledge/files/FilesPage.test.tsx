import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import type { GraphNode, SearchResult } from "../../types";
import { testRender } from "../../ui/testRender";
import { FilesPage } from "./FilesPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  searchGraph: vi.fn(),
}));

const PROJECT = "HOME-sviluppo-app";

const node = (overrides: Partial<GraphNode> = {}): GraphNode => ({
  id: "knowledge/rules/go.md",
  kind: "rule",
  project: "",
  name: "go",
  type: "",
  description: "Go style",
  bytes: 2048,
  lines: 20,
  last_commit: 1_700_000_000,
  scoped: true,
  in_degree: 0,
  out_degree: 0,
  connections: 3,
  broken_links: 0,
  orphan: false,
  promotion_candidate: false,
  uses: 1,
  topics: [],
  topic_ids: [],
  parent_id: "",
  depth: -1,
  total: 0,
  children: 0,
  ...overrides,
});

const result = (overrides: Partial<SearchResult> = {}): SearchResult => ({
  total: 1,
  projects: [PROJECT],
  nodes: [node()],
  ...overrides,
});

const lastQuery = (): unknown => vi.mocked(api.searchGraph).mock.lastCall?.[0];

describe("FilesPage list", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.searchGraph).mockResolvedValue(result());
  });

  it("shows a row with its facts and the total", async () => {
    testRender(<FilesPage path={null} />);
    const list = await screen.findByRole("list", { name: "Files" });
    const link = within(list).getByRole("link", { name: "go" });
    expect(link).toHaveAttribute("href", `#/knowledge/files/${encodeURIComponent("knowledge/rules/go.md")}`);
    const row = within(list).getByRole("listitem");
    expect(row).toHaveTextContent("Go style");
    expect(row).toHaveTextContent("Rule");
    expect(row).toHaveTextContent("Global");
    expect(row).toHaveTextContent("2.0 KiB");
    expect(row).toHaveTextContent("1 use");
    expect(row).toHaveTextContent("3 links");
    expect(screen.getByRole("status")).toHaveTextContent("1–1 of 1");
    expect(lastQuery()).toEqual({ sort: "updated", limit: 50, offset: 0 });
  });

  it("shows the project without the home prefix", async () => {
    vi.mocked(api.searchGraph).mockResolvedValue(result({ nodes: [node({ project: PROJECT })] }));
    testRender(<FilesPage path={null} />);
    const list = await screen.findByRole("list", { name: "Files" });
    expect(within(list).getByText("sviluppo-app")).toBeInTheDocument();
  });

  it("sends the search and the filters to the server", async () => {
    const user = userEvent.setup();
    testRender(<FilesPage path={null} />);
    await screen.findByRole("list", { name: "Files" });
    await user.type(screen.getByRole("textbox", { name: "Search" }), "deploy");
    await waitFor(() => {
      expect(lastQuery()).toEqual({ text: "deploy", sort: "updated", limit: 50, offset: 0 });
    });
    await user.click(screen.getByRole("checkbox", { name: "Skill" }));
    await user.click(screen.getByRole("switch", { name: "No links" }));
    await user.click(screen.getByRole("switch", { name: "Broken links" }));
    await waitFor(() => {
      expect(lastQuery()).toEqual({
        text: "deploy",
        kinds: ["skill"],
        orphans: true,
        broken: true,
        sort: "updated",
        limit: 50,
        offset: 0,
      });
    });
  });

  it("focuses the search with a slash", async () => {
    testRender(<FilesPage path={null} />);
    await screen.findByRole("list", { name: "Files" });
    fireEvent.keyDown(document.body, { key: "/", code: "Slash" });
    expect(screen.getByRole("textbox", { name: "Search" })).toHaveFocus();
  });

  it("pages through the results", async () => {
    const user = userEvent.setup();
    vi.mocked(api.searchGraph).mockResolvedValue(result({ total: 120 }));
    testRender(<FilesPage path={null} />);
    await screen.findByRole("list", { name: "Files" });
    await user.click(screen.getByRole("button", { name: "next page" }));
    await waitFor(() => {
      expect(lastQuery()).toEqual({ sort: "updated", limit: 50, offset: 50 });
    });
  });

  it("offers to clear filters when nothing matches", async () => {
    const user = userEvent.setup();
    vi.mocked(api.searchGraph).mockResolvedValue(result({ total: 0, nodes: [] }));
    testRender(<FilesPage path={null} />);
    await user.click(await screen.findByRole("switch", { name: "No links" }));
    await user.click(await screen.findByRole("button", { name: "Clear filters" }));
    expect(screen.getByRole("switch", { name: "No links" })).not.toBeChecked();
  });

  it("shows a load error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.searchGraph).mockRejectedValueOnce(new Error("down"));
    testRender(<FilesPage path={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("list", { name: "Files" })).toBeInTheDocument();
  });
});
