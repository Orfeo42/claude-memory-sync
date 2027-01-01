import { Group, NavLink, Paper, Stack, Text, VisuallyHidden } from "@mantine/core";
import { IconChecklist } from "@tabler/icons-react";
import type { JSX } from "react";
import { listHabits } from "../api";
import { hrefFor } from "../route";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import classes from "./ActivityPage.module.css";
import {
  HABIT_WEEKS,
  NO_CASES_TEXT,
  NO_HABIT,
  NO_HABIT_NAME,
  NOT_CORRECTION_NAME,
  NOT_CORRECTIONS,
} from "./labels";

const REFRESH_MS = 30_000;
const SHOWN_WEEKS = 7;
const RATED_WEEKS = 2;
const RATE_DIGITS = 1;

type Props = {
  selected: string | null;
  revision: number;
  onOpen: () => void;
};

const weekLabel = (start: string): string =>
  new Date(`${start}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });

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
    .filter((week) => week.complete)
    .slice(-RATED_WEEKS)
    .reverse();
  const rows = [
    ...habits.map((habit) => ({
      id: habit.id,
      name: habit.name,
      counts: weeks.map((week) => {
        const count = week.habits.find((item) => item.habit_id === habit.id);
        return { week, cases: count?.cases ?? 0, rate: count?.per_100_messages ?? null };
      }),
    })),
    {
      id: NO_HABIT,
      name: NO_HABIT_NAME,
      counts: weeks.map((week) => ({
        week,
        cases: week.without_habit,
        rate: week.without_habit_per_100_messages,
      })),
    },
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
              <Stack component="span" gap={4}>
                <Group component="span" gap="sm">
                  {row.counts.slice(-SHOWN_WEEKS).map(({ week, cases }) => (
                    <Stack component="span" key={week.start} gap={0} align="center">
                      <Text span size="sm">
                        {weekLabel(week.start)}
                      </Text>
                      <Text span size="sm" fw={600}>
                        {week.messages === 0 ? (
                          <>
                            <span aria-hidden>–</span>
                            <VisuallyHidden>no messages read</VisuallyHidden>
                          </>
                        ) : (
                          cases
                        )}
                      </Text>
                    </Stack>
                  ))}
                </Group>
                {completeWeeks.length > 0 && (
                  <Text span size="sm">
                    {`Per 100 messages: ${row.counts
                      .filter(({ week }) => completeWeeks.includes(week))
                      .reverse()
                      .map(
                        ({ week, rate }) =>
                          `${rate?.toFixed(RATE_DIGITS) ?? "too few messages"} (week of ${weekLabel(week.start)})`,
                      )
                      .join(", ")}`}
                  </Text>
                )}
              </Stack>
            }
          />
        ))}
        <NavLink
          className={classes.row}
          href={hrefFor({ section: "activity", view: "habits", id: NOT_CORRECTIONS })}
          active={selected === NOT_CORRECTIONS}
          aria-current={selected === NOT_CORRECTIONS ? "true" : undefined}
          onClick={onOpen}
          label={
            <Text span size="sm" fw={600}>
              {NOT_CORRECTION_NAME}
            </Text>
          }
        />
      </Paper>
    </Stack>
  );
};
