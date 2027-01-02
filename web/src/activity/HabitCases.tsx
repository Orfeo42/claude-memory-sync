import { Button, Stack } from "@mantine/core";
import { IconChecklist } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { listHabitCases } from "../api";
import type { HabitCaseQuery } from "../api";
import type { Habit } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { NO_CASES_TEXT } from "../ui/habitWeeks";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useLoad } from "../ui/useLoad";
import { HabitCaseItem } from "./HabitCaseItem";
import { NO_HABIT, NO_HABIT_NAME, NOT_CORRECTIONS } from "./labels";

const PAGE_SIZE = 20;

type Props = {
  id: string;
  habits: readonly Habit[];
  onChanged: () => void;
};

export const HabitCases = ({ id, habits, onChanged }: Props): JSX.Element => {
  const [pages, setPages] = useState(1);
  const state = useLoad(
    async (signal) => {
      const query: HabitCaseQuery =
        id === NOT_CORRECTIONS
          ? { verdict: "not_correction", limit: PAGE_SIZE }
          : {
              verdict: "counted",
              limit: PAGE_SIZE,
              ...(id === NO_HABIT ? { noHabit: true } : { habitId: id }),
            };
      const first = await listHabitCases(query, signal);
      const cases = [...first];
      let last = first.length === PAGE_SIZE ? first.at(-1) : undefined;
      for (let page = 1; page < pages && last !== undefined; page += 1) {
        const next = await listHabitCases({ ...query, before: last.at, beforeId: last.id }, signal);
        cases.push(...next);
        last = next.length === PAGE_SIZE ? next.at(-1) : undefined;
      }
      return { cases, more: last !== undefined };
    },
    [id],
  );

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }

  const { cases, more } = state.data;
  const targets = [
    ...habits.filter((item) => item.id !== id).map((item) => ({ value: item.id, label: item.name })),
    ...(id === NO_HABIT ? [] : [{ value: NO_HABIT, label: NO_HABIT_NAME }]),
  ];

  return (
    <Stack gap="sm">
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      {cases.length === 0 ? (
        <EmptyState icon={<IconChecklist aria-hidden />} title="No cases" text={NO_CASES_TEXT} />
      ) : (
        <Stack gap="xs" component="ol" m={0} p={0}>
          {cases.map((habitCase) => (
            <HabitCaseItem
              key={habitCase.id}
              habitCase={habitCase}
              targets={targets}
              secondName={habits.find((item) => item.id === habitCase.second_habit_id)?.name}
              onChanged={() => {
                state.reload();
                onChanged();
              }}
            />
          ))}
        </Stack>
      )}
      {more && (
        <Button
          variant="default"
          loading={state.reloading}
          onClick={() => {
            setPages(pages + 1);
            state.reload();
          }}
        >
          Load more
        </Button>
      )}
    </Stack>
  );
};
