import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeGraph, makeKnowledgeReport, makeReport } from "./graphData";
import { makeParam } from "./testData";
import type { Settings } from "./types";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  listProposals: vi.fn(),
  getFootprint: vi.fn(),
  getSettings: vi.fn(),
  getSyncMachines: vi.fn(),
  saveParam: vi.fn(),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
}));

vi.mock("./GraphCanvas", () => ({
  GraphCanvas: () => null,
}));

const knowledgeSettings = (value: "true" | "false"): Settings => ({
  params: [
    makeParam({ key: "knowledge_pages", kind: "bool", value, default: "false" }),
  ],
  token: { set: false, updated_at: null },
});

describe("App", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listProposals).mockResolvedValue([]);
    vi.mocked(api.getSyncMachines).mockResolvedValue({
      server: { include: [], exclude: [] },
      machines: [],
    });
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [],
      token: { set: false, updated_at: null },
    });
    window.location.hash = "";
  });

  it("hides the knowledge tab and opens proposals while the setting is off", async () => {
    render(<App />);
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Knowledge" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Proposals" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("shows the knowledge tab when the setting is true", async () => {
    vi.mocked(api.getSettings).mockResolvedValue(knowledgeSettings("true"));
    render(<App />);
    expect(await screen.findByRole("link", { name: "Knowledge" })).toBeInTheDocument();
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
  });

  it("opens the knowledge route when the setting is true", async () => {
    vi.mocked(api.getSettings).mockResolvedValue(knowledgeSettings("true"));
    vi.mocked(api.getGraphReport).mockResolvedValue(makeKnowledgeReport());
    window.location.hash = "#/knowledge";
    render(<App />);
    expect(await screen.findByText(/Pick a topic/)).toBeInTheDocument();
  });

  it("hides the knowledge tab when the settings fail to load", async () => {
    vi.mocked(api.getSettings).mockRejectedValue(new Error("down"));
    render(<App />);
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Knowledge" })).not.toBeInTheDocument();
  });

  it("shows proposals for the knowledge route while the setting is off", async () => {
    window.location.hash = "#/knowledge";
    render(<App />);
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Knowledge" })).not.toBeInTheDocument();
  });

  it("adds the knowledge tab after the setting is saved on the settings page", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getSettings).mockResolvedValue(knowledgeSettings("false"));
    vi.mocked(api.saveParam).mockResolvedValue(
      makeParam({ key: "knowledge_pages", kind: "bool", value: "true", default: "false", overridden: true }),
    );
    window.location.hash = "#/settings";
    render(<App />);
    await user.click(await screen.findByLabelText("knowledge_pages"));
    expect(screen.queryByRole("link", { name: "Knowledge" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save knowledge_pages" }));
    expect(api.saveParam).toHaveBeenCalledWith("knowledge_pages", "true");
    expect(await screen.findByRole("link", { name: "Knowledge" })).toBeInTheDocument();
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
