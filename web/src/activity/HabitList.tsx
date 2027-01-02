import { NavLink, Paper, Stack, Text } from "@mantine/core";
import { IconChecklist } from "@tabler/icons-react";
import type { JSX } from "react";
import { listHabits } from "../api";
import { hrefFor } from "../route";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { HabitGraph } from "../ui/HabitGraph";
import {
  casesInWeeks,
  habitCaseCount,
  HABIT_WEEKS,
  maxHabitRate,
  NO_CASES_TEXT,
  weekLabel,
} from "../ui/habitWeeks";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { TrendLabel } from "../ui/TrendLabel";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import classes from "./ActivityPage.module.css";
import { NO_HABIT, NO_HABIT_NAME, NOT_CORRECTION_NAME, NOT_CORRECTIONS } from "./labels";

const REFRESH_MS = 30_000;
const RATED_WEEKS = 2;
const RATE_DIGITS = 1;

type Props = {
  selected: string | null;
  revision: number;
  onOpen: () => void;
};

export const HabitList = ({ selected, revision, onOpen }: Props): JSX.Element => {
  const state = useLoad((signal) => listHabits(HABIT_WEEKS, signal), [revision]);

  useAutoReload(
    state.status === "error" ? state.retry : state.status === "ready" && !state.reloading ? state.reload : null,
    REFRESH_MS,
  );

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }

  const { habits, weeks } = state.data;
  const completeWeeks = weeks
    .filter((week) => week.complete && week.messages > 0)
    .slice(-RATED_WEEKS)
    .reverse();
  const yMax = maxHabitRate(weeks);
  const rows = [
    ...habits.map((habit) => ({
      id: habit.id,
      name: habit.name,
      trend: habit.trend,
      cases: habitCaseCount(weeks, habit.id),
    })),
    {
      id: NO_HABIT,
      name: NO_HABIT_NAME,
      trend: null,
      cases: weeks.reduce((total, week) => total + week.without_habit, 0),
    },
    { id: NOT_CORRECTIONS, name: NOT_CORRECTION_NAME, trend: null, cases: null },
  ];

  return (
    <Stack gap="md">
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      {(habits.length === 0 || weeks.every((week) => week.messages === 0)) && (
        <EmptyState icon={<IconChecklist aria-hidden />} title="No cases yet" text={NO_CASES_TEXT} />
      )}
      {completeWeeks.length > 0 && (
        <Text c="dimmed">
          {`Commands with an error in the output, per 100: ${completeWeeks
            .map(
              (week) =>
                `${week.commands_with_errors_per_100?.toFixed(RATE_DIGITS) ?? "too few commands"} (week of ${weekLabel(week.start)})`,
            )
            .join(", ")}`}
        </Text>
      )}
      <Paper withBorder style={{ overflow: "hidden" }}>
        {rows.map((row) => (
          <NavLink
            key={row.id}
            className={classes.row}
            href={hrefFor({ section: "activity", view: "habits", id: row.id })}
            active={row.id === selected}
            aria-current={row.id === selected ? "true" : undefined}
            onClick={onOpen}
            label={
              <Text span size="sm" fw={600}>
                {row.name}
              </Text>
            }
            description={
              row.cases === null ? undefined : (
                <Stack component="span" gap={4}>
                  {row.trend !== null && (
                    <>
                      <TrendLabel trend={row.trend} />
                      <HabitGraph habitId={row.id} weeks={weeks} yMax={yMax} size="small" />
                    </>
                  )}
                  <Text span size="sm">
                    {casesInWeeks(row.cases, weeks)}
                  </Text>
                </Stack>
              )
            }
          />
        ))}
      </Paper>
    </Stack>
  );
};
