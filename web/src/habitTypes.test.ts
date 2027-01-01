import { describe, expect, it } from "vitest";
import { makeHabit, makeHabitCase, makeHabitList, makeHabitWeek } from "./testData";
import { isHabit, isHabitCase, isHabitCaseList, isHabitList } from "./types";

describe("habit guards", () => {
  it("accepts well formed values", () => {
    expect(isHabit(makeHabit())).toBe(true);
    expect(isHabitList(makeHabitList())).toBe(true);
    expect(isHabitCase(makeHabitCase({ habit_id: null, decided_at: "2026-12-23T03:00:00Z" }))).toBe(
      true,
    );
    expect(isHabitCaseList({ cases: [] })).toBe(true);
  });

  it.each([
    { ...makeHabit(), signs: "one" },
    { ...makeHabit(), position: "1" },
    null,
  ])("rejects the habit %j", (value) => {
    expect(isHabit(value)).toBe(false);
  });

  it.each([
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), messages: "2" }] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), habits: [{ habit_id: "h1" }] }] },
    { ...makeHabitList(), habits: [{}] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), complete: undefined }] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), commands_with_errors_per_100: "1" }] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), without_habit_per_100_messages: undefined }] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), habits: [{ habit_id: "h1", cases: 1 }] }] },
    { habits: [] },
  ])("rejects the list %j", (value) => {
    expect(isHabitList(value)).toBe(false);
  });

  it.each([
    { ...makeHabitCase(), verdict: "other" },
    { ...makeHabitCase(), habit_id: 1 },
    { ...makeHabitCase(), decided_at: undefined },
    { ...makeHabitCase(), user: null },
    { ...makeHabitCase(), session_id: undefined },
  ])("rejects the case %j", (value) => {
    expect(isHabitCase(value)).toBe(false);
    expect(isHabitCaseList({ cases: [value] })).toBe(false);
  });
});
