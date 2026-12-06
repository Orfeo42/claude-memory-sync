import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { ApiError } from "./api";
import { makeGraph, makeNodeDetail, makeReport } from "./graphData";
import { GraphPage } from "./GraphPage";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
  getGraphNode: vi.fn(),
}));

vi.mock("./GraphCanvas", () => ({
  GraphCanvas: ({ data }: { data: { nodes: unknown[] } }) => (
    <div data-testid="canvas">{data.nodes.length} drawn</div>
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
    expect(await screen.findByTestId("canvas")).toHaveTextContent("2 drawn");
    expect(api.getGraph).toHaveBeenLastCalledWith(
      { project: "", kind: "", type: "", orphans: false, broken: false },
      expect.anything(),
    );
    await user.click(screen.getByRole("checkbox", { name: "orphans only" }));
    await user.selectOptions(screen.getByLabelText("Kind"), "rule");
    await waitFor(() => {
      expect(api.getGraph).toHaveBeenLastCalledWith(
        { project: "", kind: "rule", type: "", orphans: true, broken: false },
        expect.anything(),
      );
    });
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
    expect(screen.getByText("missing.md")).toBeInTheDocument();
    expect(screen.getByText("projects/alpha/memory/gone.md")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "projects/alpha/memory/u.md" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "projects/alpha/memory/gone.md" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "o.md" }));
    expect(window.location.hash).toBe("#/graph/projects%2Fbeta%2Fmemory%2Fo.md");
    expect(await screen.findByTestId("canvas")).toBeInTheDocument();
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

  it("shows not found for a 404", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new ApiError("nope", 404));
    render(<GraphPage selectedId="gone" />);
    expect(await screen.findByText("Node not found.")).toBeInTheDocument();
  });
});
