import { act, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeGraph, makeKnowledgeReport, makeReport } from "./graphData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  listProposals: vi.fn(),
  getFootprint: vi.fn(),
  getSettings: vi.fn(),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
}));

vi.mock("./GraphCanvas", () => ({
  GraphCanvas: () => null,
}));

describe("App", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listProposals).mockResolvedValue([]);
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [],
      token: { set: false, updated_at: null },
    });
    window.location.hash = "";
  });

  it("renders the knowledge tab by default and marks it current", async () => {
    vi.mocked(api.getGraphReport).mockResolvedValue(makeKnowledgeReport());
    render(<App />);
    expect(await screen.findByText(/Pick a topic/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Knowledge" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("keeps proposals reachable from the nav", async () => {
    vi.mocked(api.getGraphReport).mockResolvedValue(makeKnowledgeReport());
    render(<App />);
    await screen.findByText(/Pick a topic/);
    act(() => {
      window.location.hash = "#/proposals";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
  });

  it("switches page when the hash changes", async () => {
    window.location.hash = "#/proposals";
    render(<App />);
    await screen.findByText("Nothing needs your decision.");
    act(() => {
      window.location.hash = "#/settings";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(await screen.findByText("No parameters.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Settings" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("lazy-loads the graph tab", async () => {
    vi.mocked(api.getGraph).mockResolvedValue(makeGraph());
    vi.mocked(api.getGraphReport).mockResolvedValue(makeReport());
    window.location.hash = "#/proposals";
    render(<App />);
    await screen.findByText("Nothing needs your decision.");
    act(() => {
      window.location.hash = "#/graph";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(await screen.findByRole("button", { name: "Report" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Graph" })).toHaveAttribute("aria-current", "page");
  });
});
