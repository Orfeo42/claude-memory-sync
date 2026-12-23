import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { testRender } from "../../ui/testRender";
import { graph, noteDetail, sampleGraph, topicDetail } from "./fixtures";
import { NetworkPage } from "./NetworkPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getGraph: vi.fn(),
  getGraphNode: vi.fn(),
  getNeighbourhood: vi.fn(),
  searchGraph: vi.fn(),
}));

vi.mock("./NetworkCanvas", () => ({
  NetworkCanvas: ({ data, sizeBy, colorBy, highlight }: { data: { nodes: unknown[] }; sizeBy: string; colorBy: string; highlight: string | null }) => (
    <div data-testid="canvas">
      {data.nodes.length} drawn by {sizeBy} coloured by {colorBy} highlight {highlight ?? "none"}
    </div>
  ),
}));

const unfiltered = { project: "", kinds: [], type: "", orphans: false, broken: false, projects: false, edgeKinds: [] };

describe("NetworkPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    window.location.hash = "";
    vi.mocked(api.getGraph).mockResolvedValue(sampleGraph());
    vi.mocked(api.getNeighbourhood).mockResolvedValue(graph(sampleGraph().nodes.slice(0, 2)));
    vi.mocked(api.getGraphNode).mockResolvedValue(noteDetail());
    vi.mocked(api.searchGraph).mockResolvedValue({
      total: 1,
      projects: ["HOME-alpha"],
      nodes: sampleGraph().nodes.slice(0, 1),
    });
  });

  it("loads everything without project nodes", async () => {
    testRender(<NetworkPage id={null} />);
    expect(await screen.findByTestId("canvas")).toHaveTextContent("4 drawn by connections coloured by project");
    expect(api.getGraph).toHaveBeenLastCalledWith(unfiltered, expect.anything());
    expect(screen.getByText("4 items and 2 connections")).toBeInTheDocument();
  });

  it("sends the filters to the server", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("switch", { name: "Only without links" }));
    await user.click(screen.getByRole("switch", { name: "Only broken" }));
    await user.click(screen.getByPlaceholderText("All kinds"));
    await user.click(await screen.findByRole("option", { name: "Rule" }));
    await user.click(await screen.findByRole("option", { name: "Skill" }));
    await user.click(screen.getByRole("combobox", { name: "Project" }));
    await user.click(await screen.findByRole("option", { name: "alpha" }));
    await user.click(screen.getByPlaceholderText("All connections"));
    await user.click(await screen.findByRole("option", { name: "Related" }));
    await waitFor(() => {
      expect(api.getGraph).toHaveBeenLastCalledWith(
        { ...unfiltered, project: "HOME-alpha", kinds: ["rule", "skill"], orphans: true, broken: true, edgeKinds: ["related"] },
        expect.anything(),
      );
    });
  });

  it("offers to clear filters that match nothing", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id={null} />);
    await screen.findByTestId("canvas");
    vi.mocked(api.getGraph).mockResolvedValue(graph([]));
    await user.click(screen.getByRole("switch", { name: "Only broken" }));
    expect(await screen.findByText("Nothing matches these filters.")).toBeInTheDocument();
    vi.mocked(api.getGraph).mockResolvedValue(sampleGraph());
    await user.click(screen.getByRole("button", { name: "Clear filters" }));
    expect(await screen.findByTestId("canvas")).toBeInTheDocument();
  });

  it("shows an empty knowledge base without a clear action", async () => {
    vi.mocked(api.getGraph).mockResolvedValue(graph([]));
    testRender(<NetworkPage id={null} />);
    expect(await screen.findByText("There is no knowledge yet.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Clear filters" })).toBeNull();
  });

  it("shows a load error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getGraph).mockRejectedValueOnce(new Error("boom"));
    testRender(<NetworkPage id={null} />);
    expect(await screen.findByText("boom")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByTestId("canvas")).toBeInTheDocument();
  });

  it("changes size, colour and highlight from the legend", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id={null} />);
    await screen.findByTestId("canvas");
    const legend = screen.getByRole("button", { name: "Legend" });
    if (legend.getAttribute("aria-expanded") === "false") {
      await user.click(legend);
    }
    await user.click(screen.getByRole("button", { name: "Topic" }));
    expect(screen.getByTestId("canvas")).toHaveTextContent("highlight topic");
    await user.click(screen.getByRole("radio", { name: "Uses" }));
    await user.click(screen.getByRole("radio", { name: "Kind" }));
    expect(screen.getByTestId("canvas")).toHaveTextContent("drawn by uses coloured by kind highlight none");
    await user.click(legend);
    expect(screen.queryByRole("button", { name: "Topic" })).toBeNull();
    expect(api.getGraph).toHaveBeenCalledTimes(1);
  });

  it("drops a highlight whose legend entry is gone after a focus change", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id="a" />);
    await screen.findByTestId("canvas");
    const legend = screen.getByRole("button", { name: "Legend" });
    if (legend.getAttribute("aria-expanded") === "false") {
      await user.click(legend);
    }
    await user.click(screen.getByRole("button", { name: "Topic" }));
    expect(screen.getByTestId("canvas")).toHaveTextContent("highlight topic");
    vi.mocked(api.getNeighbourhood).mockResolvedValue(
      graph(sampleGraph().nodes.filter((node) => node.kind !== "topic")),
    );
    await user.click(await screen.findByRole("button", { name: /Show only what is near|Focus/ }));
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Topic" })).toBeNull();
    });
    expect(screen.getByTestId("canvas")).toHaveTextContent("highlight none");
  });

  it("opens a search result", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id={null} />);
    await screen.findByTestId("canvas");
    await user.type(screen.getByRole("searchbox", { name: "Search the network" }), "note");
    await user.click(await screen.findByRole("option", { name: /^a/ }));
    expect(api.searchGraph).toHaveBeenLastCalledWith(
      { text: "note", limit: 10, sort: "connections" },
      expect.anything(),
    );
    expect(window.location.hash).toBe("#/knowledge/network/a");
  });

  it("describes the selected note with links, uses and content", async () => {
    testRender(<NetworkPage id="a" />);
    const panel = await screen.findByRole("complementary", { name: "Selected item" });
    expect(await within(panel).findByRole("heading", { name: "note-a" })).toBeInTheDocument();
    expect(within(panel).getByText("Uses (90 days)").nextElementSibling).toHaveTextContent("7");
    expect(within(panel).getByText("Last used").nextElementSibling).toHaveTextContent("2026-11-30");
    expect(within(panel).getByRole("link", { name: "note-b" })).toHaveAttribute("href", "#/knowledge/network/b");
    expect(within(panel).getByText(/inferred/)).toBeInTheDocument();
    expect(within(panel).getByRole("link", { name: "testing" })).toHaveAttribute(
      "href",
      "#/knowledge/network/topics%2Ftesting.md",
    );
    expect(within(panel).getByText("missing.md")).toBeInTheDocument();
    expect(within(panel).getByRole("link", { name: "Open in Files" })).toHaveAttribute("href", "#/knowledge/files/a");
    expect(within(panel).getByRole("heading", { name: "Heading" })).toBeInTheDocument();
    expect(within(panel).queryByText(/name: a/)).toBeNull();
  });

  it("shows the page of a topic", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(topicDetail());
    testRender(<NetworkPage id="t" />);
    expect(await screen.findByRole("heading", { name: "unit-tests" })).toBeInTheDocument();
    expect(screen.getByText("Tests use table-driven cases.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "source-note" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Sub-topics" })).toHaveTextContent("mocks");
    expect(screen.getByRole("region", { name: "Related" })).toHaveTextContent("tests gate deploys");
    expect(screen.getByRole("region", { name: "Notes" })).toHaveTextContent("note-b");
    expect(screen.getByText("Entries beneath").nextElementSibling).toHaveTextContent("3");
  });

  it("says when a topic has no facts", async () => {
    const detail = topicDetail();
    vi.mocked(api.getGraphNode).mockResolvedValue({ ...detail, page: { related: [], facts: [], children: [], notes: [] } });
    testRender(<NetworkPage id="t" />);
    expect(await screen.findByText("No consolidated facts yet.")).toBeInTheDocument();
  });

  it("says when the selected item does not exist", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("nope", 404));
    testRender(<NetworkPage id="gone" />);
    expect(await screen.findByText("This item was not found.")).toBeInTheDocument();
  });

  it("shows other panel errors with a retry", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new Error("kaput"));
    testRender(<NetworkPage id="a" />);
    expect(await screen.findByText("kaput")).toBeInTheDocument();
  });

  it("focuses on a neighbourhood, changes depth and returns", async () => {
    const user = userEvent.setup();
    testRender(<NetworkPage id="a" />);
    await screen.findByRole("heading", { name: "note-a" });
    await user.click(screen.getByRole("button", { name: "Focus on neighbourhood" }));
    await waitFor(() => {
      expect(screen.getByTestId("canvas")).toHaveTextContent("2 drawn");
    });
    expect(api.getNeighbourhood).toHaveBeenLastCalledWith("a", 1, expect.anything());
    expect(screen.getByRole("switch", { name: "Only broken" })).toBeDisabled();
    await user.click(screen.getByRole("radio", { name: "3" }));
    await waitFor(() => {
      expect(api.getNeighbourhood).toHaveBeenLastCalledWith("a", 3, expect.anything());
    });
    await user.click(screen.getByRole("button", { name: "Show everything" }));
    await waitFor(() => {
      expect(screen.getByTestId("canvas")).toHaveTextContent("4 drawn");
    });
  });

  it("moves the focus to an item outside the neighbourhood", async () => {
    const user = userEvent.setup();
    const { rerender } = testRender(<NetworkPage id="a" />);
    await screen.findByRole("heading", { name: "note-a" });
    await user.click(screen.getByRole("button", { name: "Focus on neighbourhood" }));
    await user.click(screen.getByRole("radio", { name: "2" }));
    await waitFor(() => {
      expect(screen.getByTestId("canvas")).toHaveTextContent("2 drawn");
    });
    vi.mocked(api.getNeighbourhood).mockClear();
    rerender(<NetworkPage id="b" />);
    expect(api.getNeighbourhood).not.toHaveBeenCalled();
    rerender(<NetworkPage id="elsewhere" />);
    await waitFor(() => {
      expect(api.getNeighbourhood).toHaveBeenLastCalledWith("elsewhere", 2, expect.anything());
    });
  });

  it("clears the selection with Escape and the close button", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/knowledge/network/a";
    testRender(<NetworkPage id="a" />);
    await screen.findByRole("heading", { name: "note-a" });
    await user.keyboard("{Escape}");
    expect(window.location.hash).toBe("#/knowledge/network");
    window.location.hash = "#/knowledge/network/a";
    await user.click(screen.getByRole("button", { name: "Close panel" }));
    expect(window.location.hash).toBe("#/knowledge/network");
  });

  it("enters and leaves full screen", async () => {
    const user = userEvent.setup();
    const request = vi.fn().mockResolvedValue(undefined);
    const exit = vi.fn().mockResolvedValue(undefined);
    HTMLElement.prototype.requestFullscreen = request;
    document.exitFullscreen = exit;
    let element: Element | null = null;
    Object.defineProperty(document, "fullscreenElement", { configurable: true, get: () => element });
    testRender(<NetworkPage id={null} />);
    await screen.findByTestId("canvas");
    await user.click(screen.getByRole("button", { name: "Full screen" }));
    expect(request).toHaveBeenCalled();
    element = document.body;
    act(() => {
      document.dispatchEvent(new Event("fullscreenchange"));
    });
    await user.click(screen.getByRole("button", { name: "Leave full screen" }));
    expect(exit).toHaveBeenCalled();
  });
});
