import { fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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

const render = (weeks: readonly HabitWeek[]): HTMLElement =>
  testRender(<HabitGraph habitId="h1" weeks={weeks} yMax={2} />).container;

const PLOT_WIDTH = 300;
const PLOT_HEIGHT = 48;
const NEAR_RIGHT_EDGE = 290;
const NEAR_LEFT_EDGE = 10;

const pointAt = (weeks: readonly HabitWeek[], clientX: number): void => {
  vi.spyOn(Element.prototype, "clientWidth", "get").mockReturnValue(PLOT_WIDTH);
  vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(PLOT_HEIGHT);
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(PLOT_WIDTH);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(PLOT_HEIGHT);
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
    new DOMRect(0, 0, PLOT_WIDTH, PLOT_HEIGHT),
  );
  const plot = render(weeks).querySelector(".recharts-wrapper");
  if (plot === null) {
    throw new Error("no plot");
  }
  fireEvent.mouseMove(plot, { clientX, clientY: PLOT_HEIGHT / 2 });
};

describe("HabitGraph", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the numbers of the week under the pointer", async () => {
    pointAt(twoWeeks, NEAR_RIGHT_EDGE);
    expect(await screen.findByText("Week of 21 Dec")).toBeInTheDocument();
    expect(screen.getByText("2.0 per 100 messages")).toBeInTheDocument();
    expect(screen.getByText("4 cases")).toBeInTheDocument();
  });

  it("shows a visible tooltip for a week with too few messages, with its cases", async () => {
    pointAt([...oneRatedWeek.slice(0, 2), makeHabitWeek({ start: "2026-12-28" })], NEAR_LEFT_EDGE);
    expect(await screen.findByText("Week of 14 Dec")).toBeVisible();
    expect(screen.getByText("too few messages")).toBeVisible();
    expect(screen.getByText("1 case")).toBeVisible();
  });

  it("shows a visible tooltip for a week from before the habit existed", async () => {
    pointAt([makeHabitWeek({ start: "2026-12-07", habits: [] }), ...twoWeeks], NEAR_LEFT_EDGE);
    expect(await screen.findByText("Week of 7 Dec")).toBeVisible();
    expect(screen.getByText("not counted yet")).toBeVisible();
  });

  it("hides the plot from readers and says the values per week", () => {
    const container = render(twoWeeks);
    expect(container.querySelector(".mantine-LineChart-root")?.closest("[aria-hidden]")).not.toBeNull();
    expect(
      screen.getByText("Corrections per 100 messages: week of 14 Dec: 2.0, 4 cases; week of 21 Dec: 2.0, 4 cases"),
    ).toBeInTheDocument();
  });

  it("shows nothing with fewer than two full weeks with a rate", () => {
    const container = render(oneRatedWeek);
    expect(container.querySelector(".mantine-LineChart-root")).toBeNull();
    expect(screen.queryByText(/Corrections per 100 messages/)).toBeNull();
  });

  it("says in the text that a week without an entry is not counted yet", () => {
    render([makeHabitWeek({ start: "2026-12-07", habits: [] }), ...twoWeeks]);
    expect(
      screen.getByText(
        "Corrections per 100 messages: week of 7 Dec: not counted yet; week of 14 Dec: 2.0, 4 cases; week of 21 Dec: 2.0, 4 cases",
      ),
    ).toBeInTheDocument();
  });

  it("says in the text that a week without a rate has too few messages", () => {
    render([...oneRatedWeek, makeHabitWeek({ start: "2026-12-07" })]);
    expect(
      screen.getByText(
        "Corrections per 100 messages: week of 14 Dec: too few messages, 1 case; week of 21 Dec: 2.0, 4 cases; week of 7 Dec: 2.0, 4 cases",
      ),
    ).toBeInTheDocument();
  });
});
