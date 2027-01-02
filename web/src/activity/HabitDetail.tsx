import { Button, List, Paper, Stack, Text, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { listHabits } from "../api";
import { hrefFor } from "../route";
import { hasDraft } from "../session";
import { ErrorState } from "../ui/ErrorState";
import { HabitGraph } from "../ui/HabitGraph";
import { habitCaseCount, HABIT_WEEKS, maxHabitRate } from "../ui/habitWeeks";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { TrendLabel } from "../ui/TrendLabel";
import { useLoad } from "../ui/useLoad";
import classes from "./ActivityPage.module.css";
import { HabitCases } from "./HabitCases";
import { HabitForm } from "./HabitForm";
import { NO_HABIT, NO_HABIT_NAME, NOT_CORRECTION_NAME, NOT_CORRECTIONS } from "./labels";

type Props = {
  id: string;
  onChanged: () => void;
};

export const HabitDetail = ({ id, onChanged }: Props): JSX.Element => {
  const [editing, setEditing] = useState(() => hasDraft(`habit:${id}`));
  const [casesOpened, setCasesOpened] = useState(false);
  const state = useLoad((signal) => listHabits(HABIT_WEEKS, signal), [id]);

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

  const { habits, weeks } = state.data;
  const habit = habits.find((item) => item.id === id);

  if (habit === undefined && id !== NO_HABIT && id !== NOT_CORRECTIONS) {
    return (
      <Stack>
        {back}
        <Text>This habit does not exist.</Text>
      </Stack>
    );
  }

  const casesChanged = (): void => {
    state.reload();
    onChanged();
  };
  const caseCount = habitCaseCount(weeks, id);

  return (
    <Stack gap="lg">
      {back}
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      {habit === undefined ? (
        <>
          <Title order={3}>{id === NO_HABIT ? NO_HABIT_NAME : NOT_CORRECTION_NAME}</Title>
          <Stack gap="sm" component="section">
            <Title order={4}>Cases</Title>
            <HabitCases id={id} habits={habits} onChanged={casesChanged} />
          </Stack>
        </>
      ) : (
        <>
          <Stack gap={4} align="flex-start">
            <Title order={3}>{habit.name}</Title>
            <TrendLabel trend={habit.trend} />
          </Stack>
          {editing ? (
            <HabitForm
              habit={habit}
              onSaved={() => {
                setEditing(false);
                casesChanged();
              }}
              onCancel={() => {
                setEditing(false);
              }}
            />
          ) : (
            <>
              <Stack gap="sm" component="section">
                <Title order={4}>What goes wrong</Title>
                <Text style={{ whiteSpace: "pre-wrap" }}>{habit.definition}</Text>
              </Stack>
              <Stack gap="sm" component="section">
                <Title order={4}>What to do instead</Title>
                <Paper withBorder p="md" bg="var(--mantine-primary-color-light)">
                  <Text style={{ whiteSpace: "pre-wrap" }}>
                    {habit.instead === "" ? "Nothing written yet." : habit.instead}
                  </Text>
                </Paper>
              </Stack>
              <Stack gap="sm" component="section">
                <Title order={4}>Over time</Title>
                <HabitGraph habitId={habit.id} weeks={weeks} yMax={maxHabitRate(weeks)} size="large" />
              </Stack>
              <Button
                variant="default"
                style={{ alignSelf: "flex-start" }}
                onClick={() => {
                  setEditing(true);
                }}
              >
                Edit
              </Button>
              {(habit.signs.length > 0 || habit.not_this.length > 0) && (
                <details>
                  <summary className={classes.summary}>How it is recognised</summary>
                  <Stack gap="sm" mt="sm">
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
                  </Stack>
                </details>
              )}
            </>
          )}
          <details
            onToggle={(event) => {
              if (event.currentTarget.open) {
                setCasesOpened(true);
              }
            }}
          >
            <summary className={classes.summary}>
              {weeks.length === 0
                ? "Show the cases"
                : `Show ${String(caseCount)} ${caseCount === 1 ? "case" : "cases"}`}
            </summary>
            {casesOpened && (
              <Stack mt="sm">
                <HabitCases id={id} habits={habits} onChanged={casesChanged} />
              </Stack>
            )}
          </details>
        </>
      )}
    </Stack>
  );
};
