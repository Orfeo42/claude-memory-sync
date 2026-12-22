import { Loader, NativeSelect, Stack, Title, Group } from "@mantine/core";
import { IconHistory } from "@tabler/icons-react";
import type { JSX } from "react";
import { listChanges } from "../api";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { useLoad } from "../ui/useLoad";
import { ChangeCard } from "./ChangeCard";
import { groupByDay } from "./time";

const LIMIT = 100;

const FILTERS = [
  { value: "all", label: "All changes", query: {} },
  { value: "active", label: "Not undone", query: { undone: false } },
  { value: "undone", label: "Undone", query: { undone: true } },
] as const;

export type ChangeFilter = (typeof FILTERS)[number]["value"];

type Props = {
  filter: ChangeFilter;
  onFilter: (filter: ChangeFilter) => void;
};

export const ChangeList = ({ filter, onFilter }: Props): JSX.Element => {
  const state = useLoad(
    (signal) =>
      listChanges(
        { limit: LIMIT, ...FILTERS.find((item) => item.value === filter)?.query },
        signal,
      ),
    [filter],
  );

  return (
    <Stack gap="md" maw={960}>
      <Group align="flex-end">
        <NativeSelect
          label="Show"
          value={filter}
          data={FILTERS.map(({ value, label }) => ({ value, label }))}
          onChange={(event) => {
            const next = FILTERS.find((item) => item.value === event.currentTarget.value);
            if (next !== undefined) {
              onFilter(next.value);
            }
          }}
        />
        {state.status === "ready" && state.reloading && <Loader size="sm" aria-label="Refreshing" />}
      </Group>
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && state.data.length === 0 && (
        <EmptyState
          icon={<IconHistory aria-hidden />}
          title="No changes to show"
          text="Changes the system makes to your knowledge appear here, ready to be undone."
        />
      )}
      {state.status === "ready" &&
        groupByDay(state.data.map((change) => change.created_at)).map((group) => (
          <Stack key={group.label} gap="sm" component="section">
            <Title order={3} size="h4">
              {group.label}
            </Title>
            {state.data.slice(group.start, group.end).map((change) => (
              <ChangeCard key={change.id} change={change} showRun />
            ))}
          </Stack>
        ))}
    </Stack>
  );
};
