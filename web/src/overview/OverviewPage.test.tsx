import { notifications } from "@mantine/notifications";
import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeChange, makeHabitList, makeRun } from "../testData";
import type { Attention, Overview } from "../types";
import { testRender } from "../ui/testRender";
import { OverviewPage } from "./OverviewPage";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof api>()),
  getOverview: vi.fn(),
  listHabits: vi.fn(),
  runFlow: vi.fn(),
}));

vi.mock("@mantine/notifications", () => ({ notifications: { show: vi.fn() } }));

const CONFLICT = 409;
const SERVER_ERROR = 500;
const REFRESH_MS = 60_000;
const SEVERAL_REFRESHES_MS = 3 * REFRESH_MS;
const NOW_MS = 0;
const DUE_SOON_MS = 30_000;

const calm: Attention = {
  pending_proposals: 0,
  pending_habit_suggestions: 0,
  failed_runs: [],
  held_files: [],
  machines_without_token: [],
  broken_links: 0,
  total: 0,
};

const makeOverview = (overrides: Partial<Overview> = {}): Overview => ({
  generated_at: "2026-11-02T09:00:00Z",
  attention: calm,
  flows: [
    { name: "intake", running: false, last_run: makeRun({ id: "run-1" }), next_run: "2999-01-01T00:00:00Z" },
    { name: "dream", running: true, last_run: null, next_run: null },
  ],
  machines: [
    {
      name: "alpha-pc",
      last_push: "2026-11-02T09:00:00Z",
      conflict: "local",
      active_token: true,
      held_files: 0,
    },
    { name: "beta-pc", last_push: null, conflict: "remote", active_token: false, held_files: 2 },
  ],
  store: { files: 12, topics: 3, projects: 2, bytes: 2048, always_loaded_bytes: 512 },
  latest_changes: [makeChange()],
  ...overrides,
});

const advance = async (ms: number): Promise<void> => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
};

describe("OverviewPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getOverview).mockResolvedValue(makeOverview());
    vi.mocked(api.listHabits).mockResolvedValue(makeHabitList());
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("shows the calm state when nothing needs attention", async () => {
    testRender(<OverviewPage />);
    expect(await screen.findByText("Nothing needs you")).toBeInTheDocument();
    expect(screen.queryByText(/broken link/)).toBeNull();
    expect(screen.queryByRole("link", { name: "Review in Inbox" })).toBeNull();
  });

  it.each([
    [1, "1 habit suggestion is waiting for you"],
    [3, "3 habit suggestions are waiting for you"],
  ])("says that habit suggestions wait (%i)", async (count, title) => {
    vi.mocked(api.getOverview).mockResolvedValue(
      makeOverview({ attention: { ...calm, pending_habit_suggestions: count, total: count } }),
    );
    testRender(<OverviewPage />);
    expect(await screen.findByText(title)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Review in Inbox" })).toHaveAttribute("href", "#/inbox");
  });

  it("shows every kind of attention with its link", async () => {
    vi.mocked(api.getOverview).mockResolvedValue(
      makeOverview({
        attention: {
          pending_proposals: 2,
          pending_habit_suggestions: 0,
          failed_runs: [makeRun({ id: "run-9", flow: "dream", status: "failed", error: "model timeout\nstack" })],
          held_files: [
            { machine: "alpha-pc", path: "projects/alpha-project/memory/a.md", reason: "too large" },
            { machine: "alpha-pc", path: "global/b.md", reason: "not text" },
            { machine: "beta-pc", path: "global/c.md", reason: "bad frontmatter" },
          ],
          machines_without_token: ["beta-pc"],
          broken_links: 4,
          total: 11,
        },
      }),
    );
    testRender(<OverviewPage />);
    const section = await screen.findByRole("region", { name: "Needs attention" });
    const view = within(section);
    expect(view.getByText("2 proposals are waiting for you")).toBeInTheDocument();
    expect(view.getByRole("link", { name: "Review in Inbox" })).toHaveAttribute("href", "#/inbox");
    expect(view.getByText("model timeout")).toBeInTheDocument();
    expect(view.getByText("failed")).toBeInTheDocument();
    expect(view.getByRole("link", { name: "Open the unsuccessful Dream run" })).toHaveAttribute(
      "href",
      "#/activity/run-9",
    );
    expect(view.getByText("Last run had problems")).toBeInTheDocument();
    expect(view.getAllByText("alpha-pc")).toHaveLength(2);
    expect(view.getByText("projects/alpha-project/memory/a.md")).toBeInTheDocument();
    expect(view.getByText("bad frontmatter")).toBeInTheDocument();
    expect(view.getByRole("link", { name: "Issue a token" })).toHaveAttribute("href", "#/settings/machines");
    expect(view.getByText("4 broken links")).toBeInTheDocument();
    expect(view.getByRole("link", { name: "See them in Insights" })).toHaveAttribute(
      "href",
      "#/knowledge/insights",
    );
    expect(screen.queryByText("Nothing needs you")).toBeNull();
  });

  it("shows flows, machines, store figures and latest changes", async () => {
    testRender(<OverviewPage />);
    const intake = within(await screen.findByRole("article", { name: "Intake" }));
    expect(intake.getByText("Takes in what the machines send and keeps what is new.")).toBeInTheDocument();
    expect(intake.getByText("succeeded")).toBeInTheDocument();
    expect(intake.getByRole("link", { name: "Intake" })).toHaveAttribute(
      "href",
      "#/settings/flows/intake",
    );
    expect(intake.getByRole("link", { name: "Open the last Intake run" })).toHaveAttribute(
      "href",
      "#/activity/run-1",
    );
    expect(intake.getByText(/^in \d+ years?$/)).toBeInTheDocument();
    expect(intake.queryByText("Next run: due now")).toBeNull();
    const dream = within(screen.getByRole("article", { name: "Dream" }));
    expect(dream.getByText("running now")).toBeInTheDocument();
    expect(dream.getByText("Never run")).toBeInTheDocument();
    expect(dream.getByText("Not scheduled")).toBeInTheDocument();
    expect(dream.getByRole("button", { name: "Run Dream now" })).toBeDisabled();
    const beta = within(screen.getByRole("article", { name: "beta-pc" }));
    expect(beta.getByText("Never pushed")).toBeInTheDocument();
    expect(beta.getByText("No active token")).toBeInTheDocument();
    expect(beta.getByText("2 held files")).toBeInTheDocument();
    expect(beta.getByText("On conflict, the server's copy wins")).toBeInTheDocument();
    expect(screen.getByText("2.0 KiB")).toBeInTheDocument();
    expect(screen.getByText("512 B")).toBeInTheDocument();
    expect(screen.getByText("Merged two deploy notes")).toBeInTheDocument();
    expect(screen.getByText("merged")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open run: Merged two deploy notes" })).toHaveAttribute(
      "href",
      "#/activity/run-1",
    );
  });

  it("marks an undone change", async () => {
    vi.mocked(api.getOverview).mockResolvedValue(
      makeOverview({ latest_changes: [makeChange({ undone_at: "2026-11-03T09:00:00Z" })] }),
    );
    testRender(<OverviewPage />);
    expect(await screen.findByText("undone")).toBeInTheDocument();
    expect(screen.getByText(/^Undone/)).toBeInTheDocument();
    expect(screen.getByText("Merged two deploy notes")).toBeInTheDocument();
  });

  it("does not mark a change that was not undone", async () => {
    testRender(<OverviewPage />);
    expect(await screen.findByText("Merged two deploy notes")).toBeInTheDocument();
    expect(screen.queryByText("undone")).toBeNull();
  });

  it("says a run is due now when its time is here", async () => {
    const next_run = new Date(Date.now() + DUE_SOON_MS).toISOString();
    vi.mocked(api.getOverview).mockResolvedValue(
      makeOverview({ flows: [{ name: "intake", running: false, last_run: null, next_run }] }),
    );
    testRender(<OverviewPage />);
    expect(await screen.findByText("Next run: due now")).toBeInTheDocument();
  });

  it("shows empty states", async () => {
    vi.mocked(api.getOverview).mockResolvedValue(makeOverview({ flows: [], machines: [], latest_changes: [] }));
    testRender(<OverviewPage />);
    expect(await screen.findByText("No flows")).toBeInTheDocument();
    expect(screen.getByText("No machines yet")).toBeInTheDocument();
    expect(screen.getByText("No changes yet")).toBeInTheDocument();
  });

  it("shows an error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getOverview).mockRejectedValueOnce(new api.ApiError("boom", SERVER_ERROR));
    testRender(<OverviewPage />);
    await user.click(await screen.findByRole("button", { name: "Retry" }));
    expect(await screen.findByText("Nothing needs you")).toBeInTheDocument();
  });

  it("starts a flow, notifies and reloads", async () => {
    const user = userEvent.setup();
    vi.mocked(api.runFlow).mockResolvedValue();
    testRender(<OverviewPage />);
    await user.click(await screen.findByRole("button", { name: "Run Intake now" }));
    expect(api.runFlow).toHaveBeenCalledWith("intake");
    expect(notifications.show).toHaveBeenCalledWith({ color: "green", message: "Intake started" });
    expect(api.getOverview).toHaveBeenCalledTimes(2);
  });

  it.each([
    [new api.ApiError("conflict", CONFLICT), "yellow", "Intake is already running"],
    [new api.ApiError("server down", SERVER_ERROR), "red", "server down"],
  ])("reports a run that could not start (%s)", async (error, color, message) => {
    const user = userEvent.setup();
    vi.mocked(api.runFlow).mockRejectedValue(error);
    testRender(<OverviewPage />);
    await user.click(await screen.findByRole("button", { name: "Run Intake now" }));
    expect(notifications.show).toHaveBeenCalledWith({ color, message });
    expect(api.getOverview).toHaveBeenCalledTimes(2);
  });

  it("refreshes every minute while visible and stops on unmount", async () => {
    vi.useFakeTimers();
    const view = testRender(<OverviewPage />);
    await advance(NOW_MS);
    expect(api.getOverview).toHaveBeenCalledTimes(1);
    await advance(REFRESH_MS);
    expect(api.getOverview).toHaveBeenCalledTimes(2);
    view.unmount();
    await advance(SEVERAL_REFRESHES_MS);
    expect(api.getOverview).toHaveBeenCalledTimes(2);
  });

  it("skips the refresh while the tab is hidden", async () => {
    vi.useFakeTimers();
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    testRender(<OverviewPage />);
    await advance(NOW_MS);
    await advance(SEVERAL_REFRESHES_MS);
    expect(api.getOverview).toHaveBeenCalledTimes(1);
  });

  it("keeps the old data when a refresh fails", async () => {
    vi.useFakeTimers();
    testRender(<OverviewPage />);
    await advance(NOW_MS);
    vi.mocked(api.getOverview).mockRejectedValue(new api.ApiError("server down", SERVER_ERROR));
    await advance(REFRESH_MS);
    expect(screen.getByText("Could not refresh, showing older data")).toBeInTheDocument();
    expect(screen.getByText("server down")).toBeInTheDocument();
    expect(screen.getByText("Nothing needs you")).toBeInTheDocument();
  });

  it("puts the habits between what needs attention and the flows", async () => {
    testRender(<OverviewPage />);
    await screen.findByRole("article", { name: "Guesses instead of reading" });
    const titles = screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(titles.indexOf("Habits")).toBe(titles.indexOf("Needs attention") + 2);
    expect(titles.indexOf("Flows")).toBeGreaterThan(titles.indexOf("Habits"));
  });

  it("keeps the rest of the page when the habits cannot be loaded", async () => {
    vi.mocked(api.listHabits).mockRejectedValue(new api.ApiError("no habits", SERVER_ERROR));
    testRender(<OverviewPage />);
    const section = within(await screen.findByRole("region", { name: "Habits" }));
    expect(await section.findByRole("alert")).toHaveTextContent("no habits");
    expect(screen.getByText("Nothing needs you")).toBeInTheDocument();
    expect(screen.getByRole("article", { name: "Intake" })).toBeInTheDocument();
  });

  it("loads the habits again when the page refreshes", async () => {
    vi.useFakeTimers();
    testRender(<OverviewPage />);
    await advance(NOW_MS);
    expect(api.listHabits).toHaveBeenCalledTimes(1);
    vi.mocked(api.getOverview).mockResolvedValue(makeOverview({ generated_at: "2026-11-02T09:01:00Z" }));
    await advance(REFRESH_MS);
    expect(api.listHabits).toHaveBeenCalledTimes(2);
  });
});
