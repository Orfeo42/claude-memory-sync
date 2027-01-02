import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeHabitList, makeHabitWeek, makeListedHabit } from "../testData";
import { testRender } from "../ui/testRender";
import { ActivityPage } from "./ActivityPage";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  listFlows: vi.fn(),
  listHabitCases: vi.fn(),
  listHabits: vi.fn(),
  listRuns: vi.fn(),
}));

const renderList = (): void => {
  testRender(<ActivityPage view="habits" id={null} />);
};

const row = (name: RegExp): HTMLElement => screen.getByRole("link", { name });

describe("HabitList", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    window.location.hash = "#/activity/habits";
    vi.mocked(api.listFlows).mockResolvedValue([]);
    vi.mocked(api.listRuns).mockResolvedValue([]);
    vi.mocked(api.listHabitCases).mockResolvedValue([]);
    vi.mocked(api.listHabits).mockResolvedValue(makeHabitList());
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.location.hash = "";
  });

  it("shows name, trend and case count in a row and keeps the commands line above the list", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        habits: [makeListedHabit({ trend: "better" })],
        weeks: [
          makeHabitWeek({
            start: "2026-12-14",
            commands_with_errors_per_100: null,
            habits: [{ habit_id: "h1", cases: 3, per_100_messages: null }],
          }),
          makeHabitWeek({ start: "2026-12-21" }),
          makeHabitWeek({ start: "2026-12-28", complete: false }),
        ],
      }),
    );
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).toHaveAttribute("href", "#/activity/habits/h1");
    expect(habit).toHaveTextContent("Getting better");
    expect(habit).toHaveTextContent("4 cases");
    expect(habit).not.toHaveTextContent("Per 100 messages:");
    expect(
      screen.getByText(
        "Commands with an error in the output, per 100: 2.5 (week of 21 Dec), too few commands (week of 14 Dec)",
      ),
    ).toBeInTheDocument();
    expect(row(/No habit fits/)).toHaveAttribute("href", "#/activity/habits/none");
    expect(row(/No habit fits/)).toHaveTextContent("1 case");
    expect(row(/No habit fits/)).not.toHaveTextContent("Too early to say");
    expect(row(/Not a correction/)).toHaveAttribute("href", "#/activity/habits/not-corrections");
    expect(row(/Not a correction/)).not.toHaveTextContent("cases");
    expect(api.listHabits).toHaveBeenCalledWith(12, expect.any(AbortSignal));
    expect(screen.queryByRole("heading", { name: "No cases yet" })).toBeNull();
  });

  it("shows the totals of the server even when the weeks say something else", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ cases: 24 })], without_habit: 17 }),
    );
    renderList();
    expect(await screen.findByRole("link", { name: /Guesses/ })).toHaveTextContent("24 cases");
    expect(row(/No habit fits/)).toHaveTextContent("17 cases");
  });

  it("draws the small graph once two full weeks have a rate", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: [makeHabitWeek({ start: "2026-12-14" }), makeHabitWeek({ start: "2026-12-21" })],
      }),
    );
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).toHaveTextContent("Corrections per 100 messages: week of 14 Dec: 2.0, week of 21 Dec: 2.0");
    expect(row(/No habit fits/)).toHaveTextContent(
      "Corrections per 100 messages: week of 14 Dec: 0.5, week of 21 Dec: 0.5",
    );
    expect(row(/No habit fits/)).not.toHaveTextContent("Too early to say");
    expect(row(/Not a correction/)).not.toHaveTextContent("Corrections per 100 messages");
  });

  it("shows no graph and no waiting text in a row with one full week", async () => {
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).not.toHaveTextContent("Corrections per 100 messages");
    expect(habit).not.toHaveTextContent("The graph needs");
  });

  it("keeps the order of the habits and shows a habit without cases as zero", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ id: "h2", name: "Second", cases: 0 }), makeListedHabit()] }),
    );
    renderList();
    await screen.findByRole("link", { name: /Second/ });
    expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual([
      "#/activity/habits/h2",
      "#/activity/habits/h1",
      "#/activity/habits/none",
      "#/activity/habits/not-corrections",
    ]);
    expect(row(/Second/)).toHaveTextContent("0 cases");
  });

  it("says when cases appear before any session was read", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(makeHabitList({ habits: [], weeks: [] }));
    renderList();
    expect(await screen.findByRole("heading", { name: "No cases yet" })).toBeInTheDocument();
    expect(
      screen.getByText("Cases appear after the nightly run has read the sessions."),
    ).toBeInTheDocument();
  });

  it("shows the load error and tries again after 30 seconds", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    vi.mocked(api.listHabits).mockRejectedValueOnce(new Error("down"));
    renderList();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(api.listHabits).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("link", { name: /Guesses/ })).toBeInTheDocument();
  });

  it("shows the selected habit beside the list", async () => {
    testRender(<ActivityPage view="habits" id="h1" />);
    expect(await screen.findByRole("heading", { name: "What goes wrong" })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /Guesses/, current: true })).toHaveAttribute(
      "href",
      "#/activity/habits/h1",
    );
  });

  it("goes to the habits route from the view control", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/activity";
    testRender(<ActivityPage view="runs" id={null} />);
    await user.click(within(screen.getByRole("radiogroup", { name: "View" })).getByText("Habits"));
    expect(window.location.hash).toBe("#/activity/habits");
  });

  it("leaves a week that was never read out of the command rate", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: [
          makeHabitWeek({ start: "2026-12-14", messages: 0, commands: 0, commands_with_errors_per_100: null }),
          makeHabitWeek({ start: "2026-12-21" }),
        ],
      }),
    );
    renderList();
    expect(
      await screen.findByText("Commands with an error in the output, per 100: 2.5 (week of 21 Dec)"),
    ).toBeVisible();
  });
});
