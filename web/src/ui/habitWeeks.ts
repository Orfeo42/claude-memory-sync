import type { HabitWeek } from "../types";

export const HABIT_WEEKS = 12;
export const NO_CASES_TEXT = "Cases appear after the nightly run has read the sessions.";

export type HabitPoint = {
  week: string;
  rate: number | null;
  cases: number;
};

export const weekLabel = (start: string): string =>
  new Date(`${start}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

export const habitPoints = (weeks: readonly HabitWeek[], habitId: string): HabitPoint[] =>
  weeks
    .filter((week) => week.complete)
    .map((week) => {
      const count = week.habits.find((item) => item.habit_id === habitId);
      return { week: weekLabel(week.start), rate: count?.per_100_messages ?? null, cases: count?.cases ?? 0 };
    });

export const maxHabitRate = (weeks: readonly HabitWeek[]): number =>
  Math.max(
    0,
    ...weeks
      .filter((week) => week.complete)
      .flatMap((week) => week.habits.map((item) => item.per_100_messages ?? 0)),
  );

export const habitCaseCount = (weeks: readonly HabitWeek[], habitId: string): number =>
  weeks.reduce(
    (total, week) => total + (week.habits.find((item) => item.habit_id === habitId)?.cases ?? 0),
    0,
  );

export const casesInWeeks = (cases: number, weeks: readonly HabitWeek[]): string => {
  const read = weeks.filter((week) => week.messages > 0).length;
  return `${String(cases)} ${cases === 1 ? "case" : "cases"} in ${String(read)} ${read === 1 ? "week" : "weeks"}`;
};
