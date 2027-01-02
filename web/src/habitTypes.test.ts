import { describe, expect, it } from "vitest";
import {
  makeHabit,
  makeHabitCase,
  makeHabitList,
  makeHabitSuggestion,
  makeHabitWeek,
  makeListedHabit,
} from "./testData";
import {
  isHabit,
  isHabitCase,
  isHabitCaseList,
  isHabitList,
  isHabitSuggestion,
  isHabitSuggestionDetail,
  isHabitSuggestionList,
} from "./types";

describe("habit guards", () => {
  it("accepts well formed values", () => {
    expect(isHabit(makeHabit())).toBe(true);
    expect(isHabitList(makeHabitList())).toBe(true);
    expect(isHabitCase(makeHabitCase({ habit_id: null, decided_at: "2026-12-23T03:00:00Z" }))).toBe(
      true,
    );
    expect(isHabitCaseList({ cases: [] })).toBe(true);
  });

  it.each(["better", "worse", "same", "unknown"] as const)("accepts a listed habit that is %s", (trend) => {
    expect(isHabitList(makeHabitList({ habits: [makeListedHabit({ trend, instead: "" })] }))).toBe(true);
  });

  it.each([
    { ...makeHabit(), signs: "one" },
    { ...makeHabit(), position: "1" },
    { ...makeHabit(), instead: undefined },
    { ...makeHabit(), instead: null },
    null,
  ])("rejects the habit %j", (value) => {
    expect(isHabit(value)).toBe(false);
  });

  it.each([
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), messages: "2" }] },
    { ...makeHabitList(), weeks: [{ ...makeHabitWeek(), habits: [{ habit_id: "h1" }] }] },
    { ...makeHabitList(), habits: [{}] },
    { ...makeHabitList(), habits: [{ ...makeListedHabit(), cases: undefined }] },
    { ...makeHabitList(), without_habit: undefined },
    { ...makeHabitList(), habits: [makeHabit()] },
    { ...makeHabitList(), habits: [{ ...makeListedHabit(), trend: "improved" }] },
    { ...makeHabitList(), habits: [{ ...makeListedHabit(), instead: 1 }] },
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
    { ...makeHabitCase(), sorted_habit_id: undefined },
  ])("rejects the case %j", (value) => {
    expect(isHabitCase(value)).toBe(false);
    expect(isHabitCaseList({ cases: [value] })).toBe(false);
  });

  it("accepts well formed suggestions", () => {
    const suggestion = makeHabitSuggestion({ kind: "definition", habit_id: "h1" });
    expect(isHabitSuggestion(suggestion)).toBe(true);
    expect(isHabitSuggestionList({ suggestions: [suggestion] })).toBe(true);
    const changed = { suggestion, habit: makeHabit(), cases: [makeHabitCase()], habit_changed: true };
    expect(isHabitSuggestionDetail(changed)).toBe(true);
    expect(isHabitSuggestionDetail({ suggestion, habit: null, cases: [], habit_changed: false })).toBe(true);
  });

  it.each([undefined, "false"])("rejects a suggestion detail with habit_changed %j", (habitChanged) => {
    const detail = { suggestion: makeHabitSuggestion(), habit: null, cases: [], habit_changed: habitChanged };
    expect(isHabitSuggestionDetail(detail)).toBe(false);
  });

  it.each([
    { ...makeHabitSuggestion(), kind: "other" },
    { ...makeHabitSuggestion(), status: "applied" },
    { ...makeHabitSuggestion(), case_ids: null },
    { ...makeHabitSuggestion(), decided_at: undefined },
    { ...makeHabitSuggestion(), runs_found: "2" },
  ])("rejects the suggestion %j", (value) => {
    expect(isHabitSuggestion(value)).toBe(false);
    expect(isHabitSuggestionList({ suggestions: [value] })).toBe(false);
  });
});
