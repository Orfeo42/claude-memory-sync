import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { ApiError } from "./api";
import { makeGraph, makeNodeDetail, makeProjectDetail, makeReport, makeTopicDetail } from "./graphData";
import { GraphPage } from "./GraphPage";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
  getGraphNode: vi.fn(),
}));

vi.mock("./GraphCanvas", () => ({
  GraphCanvas: ({ data, sizeBy }: { data: { nodes: unknown[] }; sizeBy: string }) => (
    <div data-testid="canvas">
      {data.nodes.length} drawn by {sizeBy}
    </div>
  ),
}));

describe("GraphPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    window.location.hash = "";
    vi.mocked(api.getGraph).mockResolvedValue(makeGraph());
    vi.mocked(api.getGraphReport).mockResolvedValue(makeReport());
    vi.mocked(api.getGraphNode).mockResolvedValue(makeNodeDetail());
  });

  it("loads the graph unfiltered and refetches with the filter", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    expect(await screen.findByTestId("canvas")).toHaveTextContent("2 drawn by links");
    expect(api.getGraph).toHaveBeenLastCalledWith(
      { project: "", kind: "", type: "", orphans: false, broken: false, index: false, projects: true },
      expect.anything(),
    );
    await user.click(screen.getByRole("checkbox", { name: "orphans only" }));
    await user.selectOptions(screen.getByLabelText("Kind"), "rule");
    await waitFor(() => {
      expect(api.getGraph).toHaveBeenLastCalledWith(
        { project: "", kind: "rule", type: "", orphans: true, broken: false, index: false, projects: true },
        expect.anything(),
      );
    });
  });

  it("has Projects checked and Index files unchecked by default", async () => {
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    expect(screen.getByRole("checkbox", { name: "Projects" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Index files" })).not.toBeChecked();
  });

  it("requests index nodes when Index files is checked", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("checkbox", { name: "Index files" }));
    await waitFor(() => {
      expect(api.getGraph).toHaveBeenLastCalledWith(
        expect.objectContaining({ index: true, projects: true }),
        expect.anything(),
      );
    });
  });

  it("stops requesting project nodes when Projects is unchecked", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("checkbox", { name: "Projects" }));
    await waitFor(() => {
      expect(api.getGraph).toHaveBeenLastCalledWith(
        expect.objectContaining({ index: false, projects: false }),
        expect.anything(),
      );
    });
  });

  it("passes the chosen size-by option to the canvas", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    expect(await screen.findByTestId("canvas")).toHaveTextContent("by links");
    await user.selectOptions(screen.getByLabelText("Size by"), "uses");
    expect(screen.getByTestId("canvas")).toHaveTextContent("by uses");
    expect(api.getGraph).toHaveBeenCalledTimes(1);
  });

  it("offers the projects of the first load in the datalist", async () => {
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    expect(document.querySelector('#graph-projects option[value="alpha"]')).not.toBeNull();
  });

  it("shows the load error", async () => {
    vi.mocked(api.getGraph).mockRejectedValue(new Error("boom"));
    render(<GraphPage selectedId={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("boom");
  });

  it("renders the report and selects a node on row click", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Report" }));
    expect(await screen.findByRole("table", { name: "Hubs" })).toBeInTheDocument();
    expect(screen.getAllByText("promote")).toHaveLength(1);
    expect(screen.getByText("o.md")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "Forget candidates" })).toBeInTheDocument();
    expect(screen.getByText("Usage data since 2026-09-07")).toBeInTheDocument();
    expect(screen.getByText("Forget candidates", { selector: "dt" }).nextElementSibling).toHaveTextContent("1");
    expect(screen.getByText("missing.md")).toBeInTheDocument();
    expect(screen.getByText("projects/alpha/memory/gone.md")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "projects/alpha/memory/u.md" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "projects/alpha/memory/gone.md" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "o.md" }));
    expect(window.location.hash).toBe("#/graph/projects%2Fbeta%2Fmemory%2Fo.md");
    expect(await screen.findByTestId("canvas")).toBeInTheDocument();
  });

  it("selects a node from the forget candidates list", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Report" }));
    await user.click(await screen.findByRole("button", { name: "f.md" }));
    expect(window.location.hash).toBe("#/graph/projects%2Fbeta%2Fmemory%2Ff.md");
  });

  it("shows the no-usage hint and empty candidates state", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getGraphReport).mockResolvedValue({
      ...makeReport(),
      usage_since: undefined,
      forget_candidates: [],
    });
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Report" }));
    expect(await screen.findByText("No usage data yet")).toBeInTheDocument();
    expect(screen.getByText("No forget candidates.")).toBeInTheDocument();
  });

  it("shows the empty candidates state when usage data exists", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getGraphReport).mockResolvedValue({ ...makeReport(), forget_candidates: [] });
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Report" }));
    expect(await screen.findByText("Usage data since 2026-09-07")).toBeInTheDocument();
    expect(screen.getByText("No forget candidates.")).toBeInTheDocument();
  });

  it("shows uses and never for an unused node", async () => {
    render(<GraphPage selectedId="projects/alpha/memory/a.md" />);
    await screen.findByRole("heading", { name: "a.md" });
    expect(screen.getByText("Uses (90 days)").nextElementSibling).toHaveTextContent("0");
    expect(screen.getByText("Last used").nextElementSibling).toHaveTextContent("never");
  });

  it("shows uses and the last used day", async () => {
    const detail = makeNodeDetail();
    vi.mocked(api.getGraphNode).mockResolvedValue({
      ...detail,
      node: { ...detail.node, uses: 7, last_used: "2026-11-30" },
    });
    render(<GraphPage selectedId="projects/alpha/memory/a.md" />);
    await screen.findByRole("heading", { name: "a.md" });
    expect(screen.getByText("Uses (90 days)").nextElementSibling).toHaveTextContent("7");
    expect(screen.getByText("Last used").nextElementSibling).toHaveTextContent("2026-11-30");
  });

  it("renders the node panel with links", async () => {
    render(<GraphPage selectedId="projects/alpha/memory/a.md" />);
    expect(await screen.findByRole("heading", { name: "a.md" })).toBeInTheDocument();
    expect(api.getGraphNode).toHaveBeenCalledWith("projects/alpha/memory/a.md", expect.anything());
    expect(screen.getByRole("link", { name: "go.md" })).toHaveAttribute(
      "href",
      "#/graph/global%2Frules%2Fgo.md",
    );
    expect(screen.getByRole("link", { name: "MEMORY.md" })).toBeInTheDocument();
    expect(screen.getByText("missing.md")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Heading" })).toBeInTheDocument();
  });

  it("shows the project reference and topic links of a memory node", async () => {
    render(<GraphPage selectedId="projects/alpha/memory/a.md" />);
    await screen.findByRole("heading", { name: "a.md" });
    expect(screen.getByText("Project", { selector: "dt" }).nextElementSibling).toHaveTextContent("alpha");
    expect(screen.getByRole("link", { name: "testing" })).toHaveAttribute(
      "href",
      "#/graph/topics%2Ftesting.md",
    );
  });

  it("shows level, entries beneath and child topics of a topic node", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(makeTopicDetail());
    render(<GraphPage selectedId="topics/unit-tests.md" />);
    await screen.findByRole("heading", { name: "unit-tests" });
    expect(screen.getByText("Description").nextElementSibling).toHaveTextContent("Unit test style");
    expect(screen.getByText("Parent", { selector: "dt" }).nextElementSibling).toHaveTextContent("testing");
    expect(screen.getByRole("link", { name: "a.md" })).toHaveAttribute(
      "href",
      "#/graph/projects%2Falpha%2Fmemory%2Fa.md",
    );
    expect(screen.getByText("Level", { selector: "dt" }).nextElementSibling).toHaveTextContent("1");
    expect(screen.getByText("Own entries", { selector: "dt" }).nextElementSibling).toHaveTextContent("2");
    expect(screen.getByText("Entries beneath", { selector: "dt" }).nextElementSibling).toHaveTextContent("3");
    expect(screen.getByRole("region", { name: "Child topics" })).toHaveTextContent("mocks");
    expect(screen.getByRole("region", { name: "Entries" })).toHaveTextContent("a.md");
  });

  it("shows the member list of a project node", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(makeProjectDetail());
    render(<GraphPage selectedId="projects/alpha" />);
    await screen.findByRole("heading", { name: "alpha" });
    expect(screen.getByRole("link", { name: "a.md" })).toBeInTheDocument();
    expect(screen.queryByText("Last commit")).toBeNull();
  });

  it("renders the topics and without-a-topic sections of the report", async () => {
    const user = userEvent.setup();
    render(<GraphPage selectedId={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Report" }));
    expect(await screen.findByRole("table", { name: "Topics" })).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "Without a topic" })).toBeInTheDocument();
    expect(screen.getByText("Topics", { selector: "dt" }).nextElementSibling).toHaveTextContent("2");
    expect(screen.getByText("Without a topic", { selector: "dt" }).nextElementSibling).toHaveTextContent("4");
    expect(screen.getByText("Root topics", { selector: "dt" }).nextElementSibling).toHaveTextContent("1");
    expect(screen.getByText("Max depth", { selector: "dt" }).nextElementSibling).toHaveTextContent("1");
    const row = screen.getByRole("button", { name: "unit-tests" }).closest("td");
    expect(row?.getAttribute("style")).toContain("padding-left: 1.25rem");
    expect(row?.nextElementSibling).toHaveTextContent("2");
    expect(row?.nextElementSibling?.nextElementSibling).toHaveTextContent("2");
    await user.click(screen.getByRole("button", { name: "unit-tests" }));
    expect(window.location.hash).toBe("#/graph/topics%2Funit-tests.md");
  });

  it("shows not found for a 404", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new ApiError("nope", 404));
    render(<GraphPage selectedId="gone" />);
    expect(await screen.findByText("Node not found.")).toBeInTheDocument();
  });
});
