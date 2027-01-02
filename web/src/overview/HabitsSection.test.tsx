import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeHabitList, makeHabitWeek, makeListedHabit } from "../testData";
import { testRender } from "../ui/testRender";
import { HabitsSection } from "./HabitsSection";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof api>()),
  listHabits: vi.fn(),
}));

const renderSection = (): void => {
  testRender(<HabitsSection pageLoadedAt="2026-11-02T09:00:00Z" />);
};

describe("HabitsSection", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listHabits).mockResolvedValue(makeHabitList());
  });

  it("shows one card per habit in the order of the server", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        habits: [makeListedHabit({ id: "h2", name: "Second", trend: "same" }), makeListedHabit({ trend: "better" })],
        weeks: [makeHabitWeek({ start: "2026-12-14" }), makeHabitWeek({ start: "2026-12-21" })],
      }),
    );
    renderSection();
    const second = await screen.findByRole("article", { name: "Second" });
    expect(screen.getAllByRole("article").map((card) => card.getAttribute("aria-label"))).toEqual([
      "Second",
      "Guesses instead of reading",
    ]);
    expect(within(second).getByRole("link", { name: "Second" })).toHaveAttribute("href", "#/activity/habits/h2");
    expect(second).toHaveTextContent("No clear change");
    const first = screen.getByRole("article", { name: "Guesses instead of reading" });
    expect(first).toHaveTextContent("Getting better");
    expect(first).toHaveTextContent("4 cases");
    expect(first).toHaveTextContent("Corrections per 100 messages: week of 14 Dec: 2.0, week of 21 Dec: 2.0");
    expect(api.listHabits).toHaveBeenCalledWith(12, expect.any(AbortSignal));
  });

  it("shows the total of the server even when the weeks say something else", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(makeHabitList({ habits: [makeListedHabit({ cases: 24 })] }));
    renderSection();
    expect(await screen.findByRole("article")).toHaveTextContent("24 cases");
  });

  it("shows one empty state when no week has a message", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ weeks: [makeHabitWeek({ messages: 0, habits: [] })] }),
    );
    renderSection();
    expect(await screen.findByRole("heading", { name: "No cases yet" })).toBeInTheDocument();
    expect(screen.getByText("Cases appear after the nightly run has read the sessions.")).toBeInTheDocument();
    expect(screen.queryByRole("article")).toBeNull();
  });

  it("shows the load error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listHabits).mockRejectedValueOnce(new Error("down"));
    renderSection();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("article", { name: "Guesses instead of reading" })).toBeInTheDocument();
  });
});
