import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeHabitWeek } from "../testData";
import type { HabitWeek } from "../types";
import { HabitGraph } from "./HabitGraph";
import { testRender } from "./testRender";

const twoWeeks: HabitWeek[] = [
  makeHabitWeek({ start: "2026-12-14" }),
  makeHabitWeek({ start: "2026-12-21" }),
];

const oneRatedWeek: HabitWeek[] = [
  makeHabitWeek({ start: "2026-12-14", habits: [{ habit_id: "h1", cases: 1, per_100_messages: null }] }),
  makeHabitWeek({ start: "2026-12-21" }),
  makeHabitWeek({ start: "2026-12-28", complete: false, messages: 3 }),
];

const render = (weeks: readonly HabitWeek[], size: "small" | "large"): HTMLElement =>
  testRender(<HabitGraph habitId="h1" weeks={weeks} yMax={2} size={size} />).container;

describe("HabitGraph", () => {
  it("hides the plot from readers and says the values per week", () => {
    const container = render(twoWeeks, "small");
    expect(container.querySelector(".mantine-LineChart-root")?.closest("[aria-hidden]")).not.toBeNull();
    expect(
      screen.getByText("Corrections per 100 messages: week of 14 Dec: 2.0, week of 21 Dec: 2.0"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Show as table")).toBeNull();
  });

  it("shows nothing small with fewer than two full weeks with a rate", () => {
    const container = render(oneRatedWeek, "small");
    expect(container.querySelector(".mantine-LineChart-root")).toBeNull();
    expect(screen.queryByText(/The graph needs/)).toBeNull();
    expect(screen.queryByText(/Corrections per 100 messages/)).toBeNull();
  });

  it("says large when the graph starts and still shows the table", () => {
    const container = render(oneRatedWeek, "large");
    expect(
      screen.getByText(
        "The graph needs two full weeks with at least 50 messages each, counted from the week after the habit was added.",
      ),
    ).toBeInTheDocument();
    expect(container.querySelector(".mantine-LineChart-root")).toBeNull();
    expect(screen.getByText("Show as table").closest("details")).not.toHaveAttribute("open");
  });

  it("lists the weeks with messages in the table and marks the running one", () => {
    render(
      [
        makeHabitWeek({ start: "2026-12-07", messages: 0, habits: [] }),
        ...oneRatedWeek,
      ],
      "large",
    );
    const rows = within(screen.getByRole("table", { hidden: true }))
      .getAllByRole("row", { hidden: true })
      .slice(1)
      .map((row) => within(row).getAllByRole("cell", { hidden: true }).map((cell) => cell.textContent));
    expect(rows).toEqual([
      ["14 Dec", "200", "1", "too few messages"],
      ["21 Dec", "200", "4", "2.0"],
      ["28 Dec (so far)", "3", "4", "2.0"],
    ]);
  });

  it("says for the corrections without a habit only when the graph starts", () => {
    testRender(<HabitGraph habitId={null} weeks={[makeHabitWeek()]} yMax={2} size="large" />);
    expect(screen.getByText("The graph needs two full weeks with at least 50 messages each.")).toBeInTheDocument();
  });

  it("says in the text and the table that a week without an entry is not counted yet", () => {
    render([makeHabitWeek({ start: "2026-12-07", habits: [] }), ...twoWeeks], "large");
    expect(
      screen.getByText(
        "Corrections per 100 messages: week of 7 Dec: not counted yet, week of 14 Dec: 2.0, week of 21 Dec: 2.0",
      ),
    ).toBeInTheDocument();
    const table = within(screen.getByRole("table", { hidden: true }));
    expect(
      within(table.getByRole("row", { name: /^7 Dec/, hidden: true }))
        .getAllByRole("cell", { hidden: true })
        .map((cell) => cell.textContent),
    ).toEqual(["7 Dec", "200", "–", "not counted yet"]);
  });
});
