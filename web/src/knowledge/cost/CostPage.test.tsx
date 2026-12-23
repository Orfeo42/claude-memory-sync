import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import type { Footprint } from "../../types";
import { testRender } from "../../ui/testRender";
import { CostPage } from "./CostPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getFootprint: vi.fn(),
  getLibrary: vi.fn(),
}));

const footprint: Footprint = {
  generated_at: "2026-11-06T10:00:00Z",
  projects: [
    {
      key: "HOME-alpha",
      notes_bytes: 5120,
      entries: 4,
      sessions: 12,
      start_context_avg: 31000,
      tokens_per_session: 540000,
    },
    {
      key: "beta",
      notes_bytes: 20480,
      entries: 30,
      sessions: 0,
      start_context_avg: 0,
      tokens_per_session: 0,
    },
  ],
  global: {
    instructions_bytes: 2048,
    rules_unconditional_bytes: 512,
    rules_scoped_bytes: 100,
    rules_unconditional: ["git.md"],
    rules_scoped: ["helm.md", "ts.md"],
    skills: 7,
    unconditional_rules: [{ path: "knowledge/rules/git.md", name: "git", bytes: 512 }],
    scoped_rules: [
      { path: "knowledge/rules/ts.md", name: "ts", bytes: 90, applies_to: ["**/*.ts", "**/*.tsx"] },
      { path: "knowledge/rules/helm.md", name: "helm", bytes: 10, applies_to: ["charts/**"] },
    ],
  },
  usage_window_days: 30,
  usage_since: "2026-11-08",
};

const library = { always_loaded_bytes: 2560, files: [] };

const rowOf = (name: string): HTMLElement => {
  const row = screen.getByRole("rowheader", { name }).closest("tr");
  if (row === null) {
    throw new Error("row not found");
  }
  return row;
};

describe("CostPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getFootprint).mockResolvedValue(footprint);
    vi.mocked(api.getLibrary).mockResolvedValue(library);
  });

  it("shows what every session loads", async () => {
    testRender(<CostPage />);
    expect(await screen.findByText("2.5 KiB")).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Instructions" })).toHaveTextContent("2.0 KiB");
    expect(screen.getByRole("group", { name: "Always-on rules" })).toHaveTextContent("512 B");
    expect(screen.getByRole("group", { name: "Scoped rules" })).toHaveTextContent("100 B");
    expect(screen.getByRole("group", { name: "Skills" })).toHaveTextContent("7");
  });

  it("shows the projects in server order with session figures or dashes", async () => {
    testRender(<CostPage />);
    await screen.findByRole("rowheader", { name: "alpha" });
    expect(screen.getAllByRole("rowheader").map((cell) => cell.textContent)).toEqual(["alpha", "beta"]);
    expect(rowOf("alpha")).toHaveTextContent("5.0 KiB");
    expect(rowOf("alpha")).toHaveTextContent("12");
    expect(rowOf("alpha")).toHaveTextContent("31K tokens");
    expect(rowOf("alpha")).toHaveTextContent("540K");
    expect(within(rowOf("beta")).getAllByText("–")).toHaveLength(3);
    expect(screen.getByText(/last 30 days, data since 2026-11-08/)).toBeInTheDocument();
  });

  it("links the rules to Files, split by when they load", async () => {
    testRender(<CostPage />);
    const always = await screen.findByRole("region", { name: "Always loaded" });
    expect(within(always).getByRole("link", { name: "git" })).toHaveAttribute(
      "href",
      `#/knowledge/files/${encodeURIComponent("knowledge/rules/git.md")}`,
    );
    const scoped = screen.getByRole("region", { name: "Loaded for matching files" });
    expect(within(scoped).getByRole("link", { name: "ts" })).toBeInTheDocument();
    expect(within(scoped).queryByRole("link", { name: "git" })).toBeNull();
    expect(within(scoped).getAllByRole("link").map((link) => link.textContent)).toEqual(["ts", "helm"]);
    expect(scoped).toHaveTextContent("90 B");
    expect(within(scoped).getByText("**/*.tsx")).toBeInTheDocument();
    expect(always).toHaveTextContent("512 B");
  });

  it("shows no usage data yet and an empty project state", async () => {
    vi.mocked(api.getFootprint).mockResolvedValue({ ...footprint, projects: [], usage_since: "" });
    testRender(<CostPage />);
    expect(await screen.findByText("No projects")).toBeInTheDocument();
    expect(screen.getByText(/no usage data yet/)).toBeInTheDocument();
  });

  it("shows an error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getFootprint).mockRejectedValueOnce(new Error("nope"));
    testRender(<CostPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("nope");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("rowheader", { name: "alpha" })).toBeInTheDocument();
  });

  it("keeps the page when only the every-session total fails", async () => {
    vi.mocked(api.getLibrary).mockRejectedValue(new Error("pipeline down"));
    testRender(<CostPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("pipeline down");
    expect(screen.getByRole("link", { name: "git" })).toBeInTheDocument();
    expect(screen.getByRole("rowheader", { name: "alpha" })).toBeInTheDocument();
  });
});
