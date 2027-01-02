import { describe, expect, it } from "vitest";
import { makeHabitWeek } from "../testData";
import { casesText, habitPoints, maxHabitRate } from "./habitWeeks";

const weeks = [
  makeHabitWeek({
    start: "2026-12-07",
    habits: [
      { habit_id: "h1", cases: 2, per_100_messages: 1 },
      { habit_id: "h2", cases: 7, per_100_messages: 3.5 },
    ],
  }),
  makeHabitWeek({ start: "2026-12-14", habits: [{ habit_id: "h1", cases: 0, per_100_messages: null }] }),
  makeHabitWeek({
    start: "2026-12-21",
    complete: false,
    habits: [{ habit_id: "h1", cases: 5, per_100_messages: 9 }],
  }),
];

describe("habit weeks", () => {
  it("keeps a week without a rate as null and leaves the running week out", () => {
    expect(habitPoints(weeks, "h1")).toEqual([
      { week: "7 Dec", rate: 1, cases: 2 },
      { week: "14 Dec", rate: null, cases: 0 },
    ]);
  });

  it("keeps a week without an entry for the habit as unknown", () => {
    expect(habitPoints(weeks, "h2")).toEqual([
      { week: "7 Dec", rate: 3.5, cases: 7 },
      { week: "14 Dec", rate: null, cases: null },
    ]);
  });

  it("takes the highest rate of any habit in the full weeks", () => {
    expect(maxHabitRate(weeks)).toBe(3.5);
    expect(maxHabitRate([])).toBe(0);
  });

  it("takes the points of the corrections without a habit", () => {
    expect(habitPoints(weeks, null)).toEqual([
      { week: "7 Dec", rate: 0.5, cases: 1 },
      { week: "14 Dec", rate: 0.5, cases: 1 },
    ]);
  });

  it("includes the rate without a habit in the highest rate", () => {
    expect(maxHabitRate([...weeks, makeHabitWeek({ without_habit_per_100_messages: 6 })])).toBe(6);
  });

  it("words one and several cases", () => {
    expect(casesText(1)).toBe("1 case");
    expect(casesText(0)).toBe("0 cases");
    expect(casesText(24)).toBe("24 cases");
  });
});
