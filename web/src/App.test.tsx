import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeGraph, makeNodeDetail, makeReport } from "./graphData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getOverview: vi.fn(),
  getSession: vi.fn(),
  listProposals: vi.fn(),
  listHabitSuggestions: vi.fn(),
  getFootprint: vi.fn(),
  getSettings: vi.fn(),
  getSyncMachines: vi.fn(),
  getGraph: vi.fn(),
  getGraphReport: vi.fn(),
  searchGraph: vi.fn(),
  getLibrary: vi.fn(),
  listFlows: vi.fn(),
  listRuns: vi.fn(),
  listChanges: vi.fn(),
  listChatPrompts: vi.fn(),
  getPrompt: vi.fn(),
  getPromptHistory: vi.fn(),
  getLibraryFile: vi.fn(),
  getGraphNode: vi.fn(),
  getRun: vi.fn(),
}));

vi.mock("./knowledge/network/NetworkCanvas", () => ({
  NetworkCanvas: () => null,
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
    vi.mocked(api.getSession).mockResolvedValue({ logout_url: "" });
    vi.mocked(api.getOverview).mockResolvedValue({
      generated_at: "2026-11-02T09:00:00Z",
      attention: {
        pending_proposals: 0,
        pending_habit_suggestions: 0,
        failed_runs: [],
        held_files: [],
        machines_without_token: [],
        broken_links: 0,
        total: 0,
      },
      flows: [],
      machines: [],
      store: { files: 0, topics: 0, projects: 0, bytes: 0, always_loaded_bytes: 0 },
      latest_changes: [],
    });
    vi.mocked(api.listProposals).mockResolvedValue([]);
    vi.mocked(api.listHabitSuggestions).mockResolvedValue([]);
    vi.mocked(api.getFootprint).mockResolvedValue({
      generated_at: "2026-11-06T10:00:00Z",
      projects: [],
      global: {
        instructions_bytes: 0,
        rules_unconditional_bytes: 0,
        rules_scoped_bytes: 0,
        unconditional_rules: [],
        scoped_rules: [],
        skills: 0,
      },
      usage_window_days: 30,
      usage_since: "",
    });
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
    vi.mocked(api.getGraphNode).mockResolvedValue(makeNodeDetail());
    vi.mocked(api.searchGraph).mockResolvedValue({ total: 0, projects: [], nodes: [] });
    vi.mocked(api.getLibrary).mockResolvedValue({ always_loaded_bytes: 0, files: [] });
    vi.mocked(api.listFlows).mockResolvedValue([]);
    vi.mocked(api.listRuns).mockResolvedValue([]);
    vi.mocked(api.listChanges).mockResolvedValue([]);
    vi.mocked(api.listChatPrompts).mockResolvedValue([]);
    window.location.hash = "";
  });

  it("shows the title, the five sections and the overview by default", async () => {
    render(<App />);
    expect(screen.getByRole("heading", { level: 1, name: "Memory" })).toBeInTheDocument();
    expect(
      within(sections())
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["Overview", "Inbox", "Knowledge", "Activity", "Settings"]);
    expect(screen.getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    expect(await screen.findByText("Nothing needs you")).toBeInTheDocument();
  });

  it("switches page when the hash changes", async () => {
    render(<App />);
    go("#/inbox");
    expect(await screen.findByText("All caught up")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Inbox" })).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
  });

  it("shows the knowledge tabs and lazy-loads the network", async () => {
    window.location.hash = "#/knowledge/files";
    render(<App />);
    expect(await screen.findByRole("heading", { name: "Files" })).toBeInTheDocument();
    expect(screen.getAllByRole("tab").map((tab) => tab.getAttribute("href"))).toEqual([
      "#/knowledge/files",
      "#/knowledge/network",
      "#/knowledge/insights",
      "#/knowledge/cost",
    ]);
    go("#/knowledge/network");
    expect(await screen.findByRole("searchbox", { name: "Search the network" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Network" })).toHaveAttribute("aria-selected", "true");
  });

  it("opens a node in the network from insights", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/knowledge/insights";
    render(<App />);
    await user.click(await screen.findByRole("link", { name: "Show testing in Network" }));
    expect(window.location.hash).toBe("#/knowledge/network/topics%2Ftesting.md");
    expect(await screen.findByRole("heading", { name: "a.md" })).toBeInTheDocument();
  });

  it("shows runs and changes on activity", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/activity";
    render(<App />);
    expect(await screen.findByRole("heading", { name: "No runs to show" })).toBeInTheDocument();
    await user.click(
      within(screen.getByRole("radiogroup", { name: "View" })).getByText("Changes"),
    );
    expect(await screen.findByRole("heading", { name: "No changes to show" })).toBeInTheDocument();
  });

  it("shows the settings tabs and their pages", async () => {
    window.location.hash = "#/settings/general";
    render(<App />);
    expect(await screen.findByRole("heading", { name: "General" })).toBeInTheDocument();
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "General",
      "Flows",
      "Machines",
    ]);
    go("#/settings/flows");
    expect(await screen.findByText("No flows")).toBeInTheDocument();
    go("#/settings/machines");
    expect(await screen.findByRole("button", { name: "Add machine" })).toBeInTheDocument();
  });

  it("keeps the Flows tab active on a prompt", async () => {
    vi.mocked(api.getPrompt).mockRejectedValue(new api.ApiError("x", 404));
    window.location.hash = "#/settings/prompts/dream-plan";
    render(<App />);
    expect(await screen.findByRole("tab", { name: "Flows" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await waitFor(() => {
      expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    });
  });

  it.each([
    ["#/proposals", "#/inbox", "Inbox"],
    ["#/library/global%2Frules%2Fgo.md", "#/knowledge/files/global%2Frules%2Fgo.md", "Knowledge"],
    ["#/graph/topics%2Ftesting.md", "#/knowledge/network/topics%2Ftesting.md", "Knowledge"],
    ["#/knowledge/topics%2Ftesting.md", "#/knowledge/network/topics%2Ftesting.md", "Knowledge"],
    ["#/footprint", "#/knowledge/cost", "Knowledge"],
    ["#/runs/run-1", "#/activity/run-1", "Activity"],
    ["#/changes", "#/activity", "Activity"],
    ["#/prompts/dream-plan", "#/settings/prompts/dream-plan", "Settings"],
    ["#/settings", "#/settings/general", "Settings"],
    ["#/settings/schedules", "#/settings/flows", "Settings"],
    ["#/settings/prompts", "#/settings/flows", "Settings"],
    ["#/prompts", "#/settings/flows", "Settings"],
  ])("redirects the old link %s", async (old, current, section) => {
    vi.mocked(api.getLibraryFile).mockRejectedValue(new api.ApiError("x", 404));
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("x", 404));
    vi.mocked(api.getRun).mockRejectedValue(new api.ApiError("x", 404));
    vi.mocked(api.getPrompt).mockRejectedValue(new api.ApiError("x", 404));
    window.location.hash = old;
    render(<App />);
    await waitFor(() => {
      expect(window.location.hash).toBe(current);
    });
    await waitFor(() => {
      expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("link", { name: section })).toHaveAttribute("aria-current", "page");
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
