import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { FootprintPage } from "./FootprintPage";
import type { Footprint } from "./types";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getFootprint: vi.fn(),
}));

const footprint: Footprint = {
  generated_at: "2026-11-06T10:00:00Z",
  projects: [
    {
      key: "alpha",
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
    rules_unconditional: ["go.md"],
    rules_scoped: ["helm.md", "ts.md"],
    skills: 7,
  },
  usage_window_days: 30,
  usage_since: "2026-11-08",
};

describe("FootprintPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("renders the global block and the notes size per project", async () => {
    vi.mocked(api.getFootprint).mockResolvedValue(footprint);
    render(<FootprintPage />);
    expect(await screen.findByText(/2\.0 KiB/)).toBeInTheDocument();
    expect(screen.getByText("Instructions")).toBeInTheDocument();
    expect(screen.getByText("go.md")).toBeInTheDocument();
    expect(screen.getByText("helm.md")).toBeInTheDocument();
    expect(screen.getByText(/: 7/)).toBeInTheDocument();
    const alpha = screen
      .getByRole("rowheader", { name: "alpha" })
      .closest("tr");
    const beta = screen.getByRole("rowheader", { name: "beta" }).closest("tr");
    expect(alpha).toHaveTextContent("5.0 KiB");
    expect(beta).toHaveTextContent("20.0 KiB");
    expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
  });

  it("renders session figures for a project with sessions and dashes for zero sessions", async () => {
    vi.mocked(api.getFootprint).mockResolvedValue(footprint);
    render(<FootprintPage />);
    const alpha = (
      await screen.findByRole("rowheader", { name: "alpha" })
    ).closest("tr");
    const beta = screen.getByRole("rowheader", { name: "beta" }).closest("tr");
    expect(alpha).toHaveTextContent("12");
    expect(alpha).toHaveTextContent("31000");
    expect(alpha).toHaveTextContent("540000");
    expect(beta).not.toHaveTextContent("31000");
    expect(screen.getAllByText("–")).toHaveLength(3);
    expect(
      screen.getByText("Session figures: last 30 days, data since 2026-11-08"),
    ).toBeInTheDocument();
  });

  it("shows no usage data yet when usage_since is empty", async () => {
    vi.mocked(api.getFootprint).mockResolvedValue({
      ...footprint,
      usage_since: "",
    });
    render(<FootprintPage />);
    expect(
      await screen.findByText("Session figures: no usage data yet"),
    ).toBeInTheDocument();
  });

  it("shows an empty projects state", async () => {
    vi.mocked(api.getFootprint).mockResolvedValue({
      ...footprint,
      projects: [],
    });
    render(<FootprintPage />);
    expect(await screen.findByText("No projects.")).toBeInTheDocument();
  });

  it("shows the error", async () => {
    vi.mocked(api.getFootprint).mockRejectedValue(new Error("nope"));
    render(<FootprintPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("nope");
  });
});
