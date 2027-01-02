import { Anchor, Card, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { IconChecklist } from "@tabler/icons-react";
import { useState } from "react";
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
} from "../ui/habitWeeks";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { TrendLabel } from "../ui/TrendLabel";
import { useLoad } from "../ui/useLoad";

type Props = {
  pageLoadedAt: string;
};

export const HabitsSection = ({ pageLoadedAt }: Props): JSX.Element => {
  const state = useLoad((signal) => listHabits(HABIT_WEEKS, signal), []);
  const [seen, setSeen] = useState(pageLoadedAt);

  if (seen !== pageLoadedAt && state.status !== "loading") {
    setSeen(pageLoadedAt);
    (state.status === "ready" ? state.reload : state.retry)();
  }

  return (
    <Stack component="section" gap="md" aria-labelledby="habits-title">
      <Title order={3} id="habits-title">
        Habits
      </Title>
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          {state.data.habits.length === 0 || state.data.weeks.every((week) => week.messages === 0) ? (
            <EmptyState icon={<IconChecklist aria-hidden />} title="No cases yet" text={NO_CASES_TEXT} />
          ) : (
            <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing="md">
              {state.data.habits.map((habit) => (
                <Card key={habit.id} withBorder component="article" aria-label={habit.name}>
                  <Stack gap="xs">
                    <Title order={4}>
                      <Anchor
                        inherit
                        href={hrefFor({ section: "activity", view: "habits", id: habit.id })}
                      >
                        {habit.name}
                      </Anchor>
                    </Title>
                    <TrendLabel trend={habit.trend} />
                    <HabitGraph
                      habitId={habit.id}
                      weeks={state.data.weeks}
                      yMax={maxHabitRate(state.data.weeks)}
                      size="small"
                    />
                    <Text>
                      {casesInWeeks(habitCaseCount(state.data.weeks, habit.id), state.data.weeks)}
                    </Text>
                  </Stack>
                </Card>
              ))}
            </SimpleGrid>
          )}
        </>
      )}
    </Stack>
  );
};
