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

export const habitPoints = (weeks: readonly HabitWeek[], habitId: string): HabitPoint[] => {
  const complete = weeks.filter((week) => week.complete);
  const first = complete.findIndex((week) => week.without_habit_per_100_messages !== null);
  return complete
    .slice(Math.max(0, first))
    .map((week) => {
      const count = week.habits.find((item) => item.habit_id === habitId);
      return { week: weekLabel(week.start), rate: count?.per_100_messages ?? null, cases: count?.cases ?? null };
    });
};

export const maxHabitRate = (weeks: readonly HabitWeek[]): number =>
  Math.max(
    0,
    ...weeks
      .filter((week) => week.complete)
      .flatMap((week) => week.habits.map((item) => item.per_100_messages ?? 0)),
  );

export const casesText = (cases: number): string => (cases === 1 ? "1 case" : `${String(cases)} cases`);
