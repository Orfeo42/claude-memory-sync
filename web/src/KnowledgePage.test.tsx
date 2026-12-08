import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { makeKnowledgeReport, makeNoteDetail, makeTopicPageDetail } from "./graphData";
import { KnowledgePage } from "./KnowledgePage";
import type { NodeDetail } from "./types";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getGraphReport: vi.fn(),
  getGraphNode: vi.fn(),
}));

const tree = (): HTMLElement => screen.getByRole("navigation", { name: "Topics" });

const treeLinks = (): string[] =>
  within(tree())
    .getAllByRole("link")
    .map((link) => link.textContent);

describe("KnowledgePage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getGraphReport).mockResolvedValue(makeKnowledgeReport());
  });

  it("renders roots with descriptions and the tree with totals when nothing is selected", async () => {
    render(<KnowledgePage selectedId={null} />);
    expect(await screen.findByText(/Pick a topic/)).toBeInTheDocument();
    expect(treeLinks()).toEqual(["testing", "unit-tests", "deploy"]);
    const items = within(tree()).getAllByRole("listitem");
    expect(items[0]).toHaveTextContent("testing 7");
    expect(items[0]).toHaveAttribute("data-depth", "0");
    expect(screen.getByText("Shipping to the cluster")).toBeInTheDocument();
  });

  it("expands the path to the selected topic with indentation order and hrefs", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(makeTopicPageDetail());
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    await screen.findByRole("heading", { name: "unit-tests" });
    expect(treeLinks()).toEqual(["testing", "unit-tests", "mocks", "deploy"]);
    const items = within(tree()).getAllByRole("listitem");
    expect(items.map((item) => item.getAttribute("data-depth"))).toEqual(["0", "1", "2", "0"]);
    expect(within(tree()).getByRole("link", { name: "unit-tests" })).toHaveAttribute(
      "href",
      "#/knowledge/topics%2Funit-tests.md",
    );
  });

  it("collapses and expands a branch", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getGraphNode).mockResolvedValue(makeTopicPageDetail());
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    await screen.findByRole("heading", { name: "unit-tests" });
    expect(treeLinks()).toEqual(["testing", "unit-tests", "mocks", "deploy"]);
    await user.click(screen.getByRole("button", { name: "Collapse testing" }));
    expect(treeLinks()).toEqual(["testing", "deploy"]);
    await user.click(screen.getByRole("button", { name: "Expand testing" }));
    expect(treeLinks()).toEqual(["testing", "unit-tests", "mocks", "deploy"]);
    await user.click(screen.getByRole("button", { name: "Collapse unit-tests" }));
    expect(treeLinks()).toEqual(["testing", "unit-tests", "deploy"]);
  });

  it("filters by slug or description and keeps ancestors", async () => {
    const user = userEvent.setup();
    render(<KnowledgePage selectedId={null} />);
    await screen.findByText(/Pick a topic/);
    await user.type(screen.getByRole("searchbox", { name: "Filter topics" }), "MOCK GEN");
    expect(treeLinks()).toEqual(["testing", "unit-tests", "mocks"]);
    await user.clear(screen.getByRole("searchbox", { name: "Filter topics" }));
    await user.type(screen.getByRole("searchbox", { name: "Filter topics" }), "zzz");
    expect(screen.getByText("No topics.")).toBeInTheDocument();
  });

  it("renders every section of a topic page in order with breadcrumb and links", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(makeTopicPageDetail());
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    await screen.findByRole("heading", { name: "unit-tests" });
    expect(screen.getByText("Unit test style", { selector: "p" })).toBeInTheDocument();
    const headings = screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
    expect(headings).toEqual(["Facts", "Sub-topics", "Related", "Notes"]);
    const crumbs = screen.getByRole("navigation", { name: "Breadcrumb" });
    expect(within(crumbs).getByRole("link", { name: "testing" })).toHaveAttribute(
      "href",
      "#/knowledge/topics%2Ftesting.md",
    );
    expect(crumbs).toHaveTextContent("testing › unit-tests");
    const facts = screen.getByRole("region", { name: "Facts" });
    expect(within(facts).getByText("Tests use table-driven cases.")).toBeInTheDocument();
    expect(within(facts).getByRole("link", { name: "a.md" })).toHaveAttribute(
      "href",
      "#/knowledge/projects%2FHOME-alpha%2Fmemory%2Fa.md",
    );
    expect(within(screen.getByRole("region", { name: "Sub-topics" })).getByRole("link", { name: "mocks" })).toHaveAttribute(
      "href",
      "#/knowledge/topics%2Fmocks.md",
    );
    const related = screen.getByRole("region", { name: "Related" });
    expect(related).toHaveTextContent("tests gate deploys");
    const notes = screen.getByRole("region", { name: "Notes" });
    expect(notes).toHaveTextContent("alpha");
    expect(notes).not.toHaveTextContent("HOME-alpha");
    expect(screen.getByRole("link", { name: "Open in graph" })).toHaveAttribute(
      "href",
      "#/graph/topics%2Funit-tests.md",
    );
  });

  it("omits empty sections and says there are no facts yet", async () => {
    const detail: NodeDetail = {
      ...makeTopicPageDetail(),
      page: { related: [], facts: [], children: [], notes: [] },
    };
    vi.mocked(api.getGraphNode).mockResolvedValue(detail);
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    await screen.findByRole("heading", { name: "unit-tests" });
    expect(screen.getByText("No consolidated facts yet.")).toBeInTheDocument();
    expect(screen.queryAllByRole("heading", { level: 3 })).toHaveLength(0);
  });

  it("renders a note without frontmatter and lists its topics", async () => {
    vi.mocked(api.getGraphNode).mockResolvedValue(makeNoteDetail());
    render(<KnowledgePage selectedId="projects/HOME-alpha/memory/a.md" />);
    expect(await screen.findByRole("heading", { name: "a.md" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Heading" })).toBeInTheDocument();
    expect(screen.getByText("body text")).toBeInTheDocument();
    expect(screen.queryByText(/name: a/)).not.toBeInTheDocument();
    const topicsLine = screen.getByText(/^Topics:/);
    expect(within(topicsLine).getByRole("link", { name: "unit-tests" })).toHaveAttribute(
      "href",
      "#/knowledge/topics%2Funit-tests.md",
    );
    expect(within(topicsLine).getByRole("link", { name: "testing" })).toBeInTheDocument();
    expect(screen.getByText(/^alpha/)).toBeInTheDocument();
  });

  it("shows the report error", async () => {
    vi.mocked(api.getGraphReport).mockRejectedValue(new Error("nope"));
    render(<KnowledgePage selectedId={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("nope");
  });

  it("shows the node error", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new Error("boom"));
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    expect(await screen.findByRole("alert")).toHaveTextContent("boom");
  });

  it("shows not found for a 404", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("gone", 404));
    render(<KnowledgePage selectedId="topics/unit-tests.md" />);
    expect(await screen.findByText("Page not found.")).toBeInTheDocument();
  });
});
