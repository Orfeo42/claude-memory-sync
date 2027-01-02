import type { HabitWeek } from "../types";

export const HABIT_WEEKS = 12;
export const NO_CASES_TEXT = "Cases appear after the nightly run has read the sessions.";

export type HabitPoint = {
  week: string;
  rate: number | null;
  cases: number | null;
};

export const weekLabel = (start: string): string =>
  new Date(`${start}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

export const weekCount = (
  week: HabitWeek,
  habitId: string | null,
): { cases: number; per_100_messages: number | null } | undefined =>
  habitId === null
    ? { cases: week.without_habit, per_100_messages: week.without_habit_per_100_messages }
    : week.habits.find((item) => item.habit_id === habitId);

export const habitPoints = (weeks: readonly HabitWeek[], habitId: string | null): HabitPoint[] =>
  weeks
    .filter((week) => week.complete)
    .map((week) => {
      const count = weekCount(week, habitId);
      return { week: weekLabel(week.start), rate: count?.per_100_messages ?? null, cases: count?.cases ?? null };
    });

export const maxHabitRate = (weeks: readonly HabitWeek[]): number =>
  Math.max(
    0,
    ...weeks
      .filter((week) => week.complete)
      .flatMap((week) => [
        week.without_habit_per_100_messages ?? 0,
        ...week.habits.map((item) => item.per_100_messages ?? 0),
      ]),
  );

export const casesText = (cases: number): string => (cases === 1 ? "1 case" : `${String(cases)} cases`);
