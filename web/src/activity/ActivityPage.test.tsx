import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeFlow, makeRun } from "../testData";
import { testRender } from "../ui/testRender";
import { ActivityPage } from "./ActivityPage";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getRun: vi.fn(),
  listChanges: vi.fn(),
  listFlows: vi.fn(),
  listRuns: vi.fn(),
}));

const fullPage = Array.from({ length: 50 }, (_, index) =>
  makeRun({
    id: `run-${String(index)}`,
    started_at: `2026-11-02T09:00:${String(59 - index).padStart(2, "0")}Z`,
  }),
);

const runLinks = (): HTMLElement[] =>
  screen.getAllByRole("link", { name: /Intake|Dream/ });

const advance = async (milliseconds: number): Promise<void> => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(milliseconds);
  });
};

describe("ActivityPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    window.location.hash = "";
    vi.mocked(api.listFlows).mockResolvedValue([makeFlow(), makeFlow({ name: "dream" })]);
    vi.mocked(api.listRuns).mockResolvedValue([
      makeRun({ id: "run-2", flow: "dream", status: "failed", error: "boom", summary: {} }),
      makeRun({ id: "run-1", summary: { applied: 3 } }),
    ]);
    vi.mocked(api.listChanges).mockResolvedValue([]);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("lists runs that did something, newest first, linking to details", async () => {
    testRender(<ActivityPage view="runs" id={null} />);
    expect(await screen.findByText("3 notes applied")).toBeInTheDocument();
    expect(screen.getByText("boom")).toBeInTheDocument();
    expect(runLinks()[0]).toHaveAttribute("href", "#/activity/run-2");
    expect(api.listRuns).toHaveBeenCalledWith(
      { limit: 50, hideIdle: true },
      expect.any(AbortSignal),
    );
  });

  it("shows the trigger only when it is not the schedule", async () => {
    vi.mocked(api.listRuns).mockResolvedValue([
      makeRun({ id: "run-2", trigger: "manual" }),
      makeRun({ id: "run-1" }),
    ]);
    testRender(<ActivityPage view="runs" id={null} />);
    expect(await screen.findByText("Started by hand")).toBeInTheDocument();
    expect(screen.queryByText("On schedule")).toBeNull();
  });

  it("sends the filters to the server", async () => {
    const user = userEvent.setup();
    testRender(<ActivityPage view="runs" id={null} />);
    await screen.findByText("3 notes applied");
    await user.selectOptions(screen.getByLabelText("Status"), "failed");
    await user.selectOptions(screen.getByLabelText("Flow"), "dream");
    await user.click(screen.getByRole("switch", { name: "Hide runs that did nothing" }));
    expect(api.listRuns).toHaveBeenLastCalledWith(
      { limit: 50, flow: "dream", status: "failed" },
      expect.any(AbortSignal),
    );
  });

  it("shows the empty and error states", async () => {
    vi.mocked(api.listRuns).mockResolvedValueOnce([]);
    const view = testRender(<ActivityPage view="runs" id={null} />);
    expect(
      await screen.findByRole("heading", { name: "No runs to show" }),
    ).toBeInTheDocument();
    view.unmount();
    vi.mocked(api.listRuns).mockRejectedValue(new Error("down"));
    testRender(<ActivityPage view="runs" id={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("loads older runs using before", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listRuns).mockImplementation((query) =>
      Promise.resolve(query.before === undefined ? fullPage : [makeRun({ id: "older" })]),
    );
    testRender(<ActivityPage view="runs" id={null} />);
    await user.click(await screen.findByRole("button", { name: "Load older" }));
    expect(api.listRuns).toHaveBeenLastCalledWith(
      { limit: 50, hideIdle: true, before: "2026-11-02T09:00:10Z" },
      expect.any(AbortSignal),
    );
    expect(runLinks()).toHaveLength(51);
    expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  });

  it("refreshes every 30 seconds and keeps the list when it fails", async () => {
    vi.useFakeTimers();
    testRender(<ActivityPage view="runs" id={null} />);
    await advance(0);
    expect(api.listRuns).toHaveBeenCalledTimes(1);
    vi.mocked(api.listRuns).mockRejectedValueOnce(new Error("offline"));
    await advance(30_000);
    expect(api.listRuns).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("alert")).toHaveTextContent("offline");
    expect(runLinks()).toHaveLength(2);
  });

  it("skips the refresh while hidden and stops on unmount", async () => {
    vi.useFakeTimers();
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    const view = testRender(<ActivityPage view="runs" id={null} />);
    await advance(30_000);
    expect(api.listRuns).toHaveBeenCalledTimes(1);
    visibility.mockReturnValue("visible");
    view.unmount();
    await advance(60_000);
    expect(api.listRuns).toHaveBeenCalledTimes(1);
  });

  it("shows the selected run beside the list", async () => {
    vi.mocked(api.getRun).mockResolvedValue({ run: makeRun(), steps: [], changes: [] });
    testRender(<ActivityPage view="runs" id="run-1" />);
    expect(await screen.findByText("No steps recorded.")).toBeInTheDocument();
    const link = await screen.findByRole("link", { name: /Intake/ });
    expect(link).toHaveAttribute("aria-current", "true");
  });

  it("switches to the changes view and back", async () => {
    const user = userEvent.setup();
    testRender(<ActivityPage view="runs" id={null} />);
    const view = screen.getByRole("radiogroup", { name: "View" });
    await user.click(within(view).getByText("Changes"));
    expect(
      await screen.findByRole("heading", { name: "No changes to show" }),
    ).toBeInTheDocument();
    expect(window.location.hash).toBe("#/activity");
    await user.click(within(view).getByText("Runs"));
    expect(await screen.findByText("3 notes applied")).toBeInTheDocument();
  });
});
