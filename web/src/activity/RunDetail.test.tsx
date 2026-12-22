import { act, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeChange, makeRun, makeStep } from "../testData";
import { testRender } from "../ui/testRender";
import { RunDetail } from "./RunDetail";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getRun: vi.fn(),
}));

describe("RunDetail", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("shows the header, error and steps with output", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getRun).mockResolvedValue({
      run: makeRun({ status: "partial", error: "one client failed", summary: { held: 2 } }),
      changes: [],
      steps: [
        makeStep({ id: 1, step: "scan" }),
        makeStep({ id: 2, step: "judge:alpha", status: "lossy", output_tail: "dropped 2 lines" }),
      ],
    });
    testRender(<RunDetail id="run-1" />);
    expect(await screen.findByText("partial")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Intake" })).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("one client failed");
    expect(screen.getByText("2 files held")).toBeInTheDocument();
    expect(screen.getByText("1 min 0 s · On schedule")).toBeInTheDocument();
    expect(screen.getByText("lossy")).toBeInTheDocument();
    expect(screen.getByText("Scan the machines")).toBeInTheDocument();
    expect(screen.getByText("alpha")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /steps/ })).toBeNull();
    expect(screen.getByText("dropped 2 lines")).not.toBeVisible();
    await user.click(screen.getByText("Output"));
    expect(screen.getByText("dropped 2 lines")).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Changes" })).toBeNull();
  });

  it("collapses a long step list to the failed and lossy steps", async () => {
    const user = userEvent.setup();
    const steps = Array.from({ length: 12 }, (_, index) =>
      makeStep({ id: index + 1, step: `facts:topic-${String(index + 1)}` }),
    ).map((step) => {
      if (step.id === 3) {
        return { ...step, status: "lossy" as const };
      }
      return step.id === 9 ? { ...step, status: "failed" as const } : step;
    });
    vi.mocked(api.getRun).mockResolvedValue({ run: makeRun(), steps, changes: [] });
    testRender(<RunDetail id="run-1" />);
    await screen.findByRole("button", { name: "Show all 12 steps" });
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toEqual([
      expect.stringContaining("topic-3"),
      expect.stringContaining("topic-9"),
    ]);
    await user.click(screen.getByRole("button", { name: "Show all 12 steps" }));
    expect(screen.getAllByRole("listitem")).toHaveLength(12);
    await user.click(screen.getByRole("button", { name: "Show fewer steps" }));
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("names a project step and keeps the full key in a tooltip", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getRun).mockResolvedValue({
      run: makeRun(),
      steps: [makeStep({ step: "judge:HOME-dev-app" })],
      changes: [],
    });
    testRender(<RunDetail id="run-1" />);
    await user.hover(await screen.findByText("dev-app"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent("HOME-dev-app");
  });

  it("lists the run's changes without a run link", async () => {
    vi.mocked(api.getRun).mockResolvedValue({
      run: makeRun({ summary: {} }),
      steps: [],
      changes: [makeChange()],
    });
    testRender(<RunDetail id="run-1" />);
    expect(await screen.findByRole("heading", { name: "Changes" })).toBeInTheDocument();
    expect(screen.getByText("Merged two deploy notes")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "View run" })).toBeNull();
    expect(screen.getByText("No counted changes")).toBeInTheDocument();
    expect(screen.getByText("No steps recorded.")).toBeInTheDocument();
  });

  it("shows the API error", async () => {
    vi.mocked(api.getRun).mockRejectedValue(new api.ApiError("run not found", 404));
    testRender(<RunDetail id="nope" />);
    expect(await screen.findByRole("alert")).toHaveTextContent("run not found");
    expect(screen.getByText("Back").closest("a")).toHaveAttribute("href", "#/activity");
  });

  it("reloads only while the run is running", async () => {
    vi.useFakeTimers();
    vi.mocked(api.getRun)
      .mockResolvedValueOnce({
        run: makeRun({ status: "running", finished_at: null }),
        steps: [],
        changes: [],
      })
      .mockResolvedValue({ run: makeRun(), steps: [], changes: [] });
    testRender(<RunDetail id="run-1" />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(api.getRun).toHaveBeenCalledTimes(2);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(api.getRun).toHaveBeenCalledTimes(2);
  });
});
