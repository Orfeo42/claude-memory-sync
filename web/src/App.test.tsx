import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeGraph, makeReport } from "./graphData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  listProposals: vi.fn(),
  getFootprint: vi.fn(),
  getSettings: vi.fn(),
  getSyncMachines: vi.fn(),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
  getLibrary: vi.fn(),
  listFlows: vi.fn(),
  listRuns: vi.fn(),
  listChanges: vi.fn(),
  listPrompts: vi.fn(),
}));

vi.mock("./GraphCanvas", () => ({
  GraphCanvas: () => null,
}));

const go = (hash: string): void => {
  act(() => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
};

const sections = (): HTMLElement => screen.getByRole("navigation", { name: "Sections" });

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
    vi.mocked(api.getGraph).mockResolvedValue(makeGraph());
    vi.mocked(api.getGraphReport).mockResolvedValue(makeReport());
    vi.mocked(api.getLibrary).mockResolvedValue({ always_loaded_bytes: 0, files: [] });
    vi.mocked(api.listFlows).mockResolvedValue([]);
    vi.mocked(api.listRuns).mockResolvedValue([]);
    vi.mocked(api.listChanges).mockResolvedValue([]);
    vi.mocked(api.listPrompts).mockResolvedValue([]);
    window.location.hash = "";
  });

  it("shows the title, the five sections and the overview by default", () => {
    render(<App />);
    expect(screen.getByRole("heading", { level: 1, name: "Memory" })).toBeInTheDocument();
    expect(
      within(sections())
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Overview", "Inbox", "Knowledge", "Activity", "Settings"]);
    expect(screen.getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByText("The overview page is being built.")).toBeInTheDocument();
  });

  it("switches page when the hash changes", async () => {
    render(<App />);
    go("#/inbox");
    expect(await screen.findByText("Nothing needs your decision.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Inbox" })).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
  });

  it("shows the knowledge tabs and lazy-loads the network", async () => {
    window.location.hash = "#/knowledge/files";
    render(<App />);
    expect(await screen.findByRole("heading", { name: "Library" })).toBeInTheDocument();
    expect(screen.getAllByRole("tab").map((tab) => tab.getAttribute("href"))).toEqual([
      "#/knowledge/files",
      "#/knowledge/network",
      "#/knowledge/insights",
      "#/knowledge/cost",
    ]);
    go("#/knowledge/network");
    expect(await screen.findByRole("button", { name: "Report" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Network" })).toHaveAttribute("aria-selected", "true");
  });

  it("opens a node in the network from insights", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/knowledge/insights";
    render(<App />);
    await user.click(await screen.findByRole("button", { name: "testing" }));
    expect(window.location.hash).toBe("#/knowledge/network/topics%2Ftesting.md");
  });

  it("shows runs and changes on activity", async () => {
    window.location.hash = "#/activity";
    render(<App />);
    expect(await screen.findByText("No runs found.")).toBeInTheDocument();
    expect(await screen.findByText("No changes found.")).toBeInTheDocument();
  });

  it("shows the settings tabs and their pages", async () => {
    window.location.hash = "#/settings/general";
    render(<App />);
    expect(await screen.findByText("No parameters.")).toBeInTheDocument();
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "General",
      "Schedules",
      "Machines",
      "Prompts",
    ]);
    go("#/settings/schedules");
    expect(screen.getByRole("link", { name: "Open Activity" })).toHaveAttribute(
      "href",
      "#/activity",
    );
    go("#/settings/machines");
    expect(await screen.findByRole("button", { name: "Add machine" })).toBeInTheDocument();
    go("#/settings/prompts");
    expect(await screen.findByText("No prompts.")).toBeInTheDocument();
  });

  it("toggles the navigation from the burger button", async () => {
    const user = userEvent.setup();
    render(<App />);
    const burger = screen.getByLabelText("Toggle navigation");
    expect(burger).toHaveAttribute("aria-expanded", "false");
    await user.click(burger);
    expect(burger).toHaveAttribute("aria-expanded", "true");
  });

  it("defaults the colour scheme to the system and lets the user change it", async () => {
    const user = userEvent.setup();
    render(<App />);
    expect(screen.getByRole("radio", { name: "System" })).toBeChecked();
    await user.click(screen.getByRole("radio", { name: "Dark" }));
    expect(document.documentElement).toHaveAttribute("data-mantine-color-scheme", "dark");
    window.localStorage.clear();
  });
});
