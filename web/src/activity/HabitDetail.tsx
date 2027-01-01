import { Button, List, Stack, Text, Title } from "@mantine/core";
import { IconArrowLeft, IconChecklist } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { listHabitCases, listHabits } from "../api";
import type { HabitCaseQuery } from "../api";
import { hrefFor } from "../route";
import { hasDraft } from "../session";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useLoad } from "../ui/useLoad";
import { HabitCaseItem } from "./HabitCaseItem";
import { HabitForm } from "./HabitForm";
import {
  HABIT_WEEKS,
  NO_CASES_TEXT,
  NO_HABIT,
  NO_HABIT_NAME,
  NOT_CORRECTION_NAME,
  NOT_CORRECTIONS,
} from "./labels";

const PAGE_SIZE = 20;

type Props = {
  id: string;
  onChanged: () => void;
};

export const HabitDetail = ({ id, onChanged }: Props): JSX.Element => {
  const [pages, setPages] = useState(1);
  const [editing, setEditing] = useState(() => hasDraft(`habit:${id}`));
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
      const [{ habits }, first] = await Promise.all([
        listHabits(HABIT_WEEKS, signal),
        listHabitCases(query, signal),
      ]);
      const cases = [...first];
      let last = first.length === PAGE_SIZE ? first.at(-1) : undefined;
      for (let page = 1; page < pages && last !== undefined; page += 1) {
        const next = await listHabitCases({ ...query, before: last.at, beforeId: last.id }, signal);
        cases.push(...next);
        last = next.length === PAGE_SIZE ? next.at(-1) : undefined;
      }
      return { habits, cases, more: last !== undefined };
    },
    [id],
  );

  const back = (
    <Button
      component="a"
      href={hrefFor({ section: "activity", view: "habits", id: null })}
      variant="default"
      hiddenFrom="md"
      leftSection={<IconArrowLeft aria-hidden />}
      style={{ alignSelf: "flex-start" }}
    >
      Back
    </Button>
  );

  if (state.status !== "ready") {
    return (
      <Stack>
        {back}
        {state.status === "error" ? (
          <ErrorState message={state.message} onRetry={state.retry} />
        ) : (
          <Loading />
        )}
      </Stack>
    );
  }

  const { habits, cases, more } = state.data;
  const habit = habits.find((item) => item.id === id);

  if (habit === undefined && id !== NO_HABIT && id !== NOT_CORRECTIONS) {
    return (
      <Stack>
        {back}
        <Text>This habit does not exist.</Text>
      </Stack>
    );
  }

  const targets = [
    ...habits.filter((item) => item.id !== id).map((item) => ({ value: item.id, label: item.name })),
    ...(id === NO_HABIT ? [] : [{ value: NO_HABIT, label: NO_HABIT_NAME }]),
  ];

  return (
    <Stack gap="lg">
      {back}
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      <Stack gap="sm">
        <Title order={3}>
          {habit?.name ?? (id === NO_HABIT ? NO_HABIT_NAME : NOT_CORRECTION_NAME)}
        </Title>
        {habit !== undefined &&
          (editing ? (
            <HabitForm
              habit={habit}
              onSaved={() => {
                setEditing(false);
                state.reload();
                onChanged();
              }}
              onCancel={() => {
                setEditing(false);
              }}
            />
          ) : (
            <>
              <Text style={{ whiteSpace: "pre-wrap" }}>{habit.definition}</Text>
              {[
                { title: "Signs", lines: habit.signs },
                { title: "Not this", lines: habit.not_this },
              ].map(({ title, lines }) =>
                lines.length === 0 ? null : (
                  <Stack key={title} gap={4}>
                    <Text fw={600}>{title}</Text>
                    <List>
                      {lines.map((line) => (
                        <List.Item key={line}>{line}</List.Item>
                      ))}
                    </List>
                  </Stack>
                ),
              )}
              <Button
                variant="default"
                style={{ alignSelf: "flex-start" }}
                onClick={() => {
                  setEditing(true);
                }}
              >
                Edit
              </Button>
            </>
          ))}
      </Stack>
      <Stack gap="sm" component="section">
        <Title order={4}>Cases</Title>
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
                onDecided={() => {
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
    </Stack>
  );
};
