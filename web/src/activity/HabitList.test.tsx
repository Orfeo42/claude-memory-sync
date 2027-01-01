import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeHabit, makeHabitList, makeHabitWeek } from "../testData";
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

  it("shows the last seven weeks and the rates the server sent for the two newest complete weeks", async () => {
    const starts = [
      "2026-11-09",
      "2026-11-16",
      "2026-11-23",
      "2026-11-30",
      "2026-12-07",
      "2026-12-14",
      "2026-12-21",
      "2026-12-28",
    ];
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: starts.map((start) =>
          makeHabitWeek({
            start,
            complete: start !== "2026-12-28",
            ...(start === "2026-12-14"
              ? {
                  commands_with_errors_per_100: null,
                  without_habit_per_100_messages: null,
                  habits: [{ habit_id: "h1", cases: 4, per_100_messages: null }],
                }
              : {}),
          }),
        ),
      }),
    );
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).toHaveAttribute("href", "#/activity/habits/h1");
    expect(habit).not.toHaveTextContent("9 Nov");
    expect(habit).toHaveTextContent("16 Nov4");
    expect(habit).toHaveTextContent("28 Dec4");
    expect(habit).toHaveTextContent(
      "Per 100 messages: 2.0 (week of 21 Dec), too few messages (week of 14 Dec)",
    );
    expect(
      screen.getByText(
        "Commands with an error in the output, per 100: 2.5 (week of 21 Dec), too few commands (week of 14 Dec)",
      ),
    ).toBeInTheDocument();
    expect(row(/No habit fits/)).toHaveAttribute("href", "#/activity/habits/none");
    expect(row(/No habit fits/)).toHaveTextContent(
      "Per 100 messages: 0.5 (week of 21 Dec), too few messages (week of 14 Dec)",
    );
    expect(row(/Not a correction/)).toHaveAttribute("href", "#/activity/habits/not-corrections");
    expect(api.listHabits).toHaveBeenCalledWith(12, expect.any(AbortSignal));
    expect(screen.queryByRole("heading", { name: "No cases yet" })).toBeNull();
  });

  it("keeps the order of the habits and counts a week without the habit as zero", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeHabit({ id: "h2", name: "Second" }), makeHabit()] }),
    );
    renderList();
    await screen.findByRole("link", { name: /Second/ });
    expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual([
      "#/activity/habits/h2",
      "#/activity/habits/h1",
      "#/activity/habits/none",
      "#/activity/habits/not-corrections",
    ]);
    expect(row(/Second/)).toHaveTextContent("21 Dec0");
  });

  it("shows a dash for a week in which no message was read", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: [makeHabitWeek({ start: "2026-12-14", messages: 0, without_habit: 0, habits: [] })],
      }),
    );
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).toHaveTextContent("14 Dec–no messages read");
    expect(habit).not.toHaveTextContent("14 Dec0");
    expect(within(habit).getByText("–")).toHaveAttribute("aria-hidden", "true");
    expect(row(/No habit fits/)).toHaveTextContent("14 Dec–no messages read");
  });

  it("shows zero for a read week without cases", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: [makeHabitWeek({ start: "2026-12-14", messages: 5, without_habit: 0, habits: [] })],
      }),
    );
    renderList();
    const habit = await screen.findByRole("link", { name: /Guesses/ });
    expect(habit).toHaveTextContent("14 Dec0");
    expect(habit).not.toHaveTextContent("no messages read");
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
    expect(await screen.findByRole("heading", { name: "Cases" })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /Per 100/, current: true })).toHaveAttribute(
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
});
