import { describe, expect, it } from "vitest";
import { makeHabitWeek } from "../testData";
import { casesInWeeks, habitCaseCount, habitPoints, maxHabitRate } from "./habitWeeks";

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

  it("takes the highest rate of any habit in the full weeks", () => {
    expect(maxHabitRate(weeks)).toBe(3.5);
    expect(maxHabitRate([])).toBe(0);
  });

  it("adds the cases of every loaded week", () => {
    expect(habitCaseCount(weeks, "h1")).toBe(7);
    expect(habitCaseCount(weeks, "gone")).toBe(0);
  });

  it("words one and several cases and weeks", () => {
    expect(casesInWeeks(1, [makeHabitWeek()])).toBe("1 case in 1 week");
    expect(casesInWeeks(0, [makeHabitWeek(), makeHabitWeek({ messages: 0 }), makeHabitWeek()])).toBe("0 cases in 2 weeks");
  });
});
