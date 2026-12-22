import { Button, Group, Loader, NativeSelect, Stack, Title } from "@mantine/core";
import { IconHistory } from "@tabler/icons-react";
import type { JSX } from "react";
import { listChanges, listFlows } from "../api";
import type { Change } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import { flowName, LIBRARY_FLOW } from "../ui/names";
import { ChangeCard } from "./ChangeCard";
import { groupByDay } from "./time";

const PAGE_SIZE = 50;
const REFRESH_MS = 30_000;

const UNDONE_FILTERS = [
  { value: "all", label: "All changes", query: {} },
  { value: "active", label: "Not undone", query: { undone: false } },
  { value: "undone", label: "Undone", query: { undone: true } },
] as const;

export type ChangeFilters = {
  flow: string;
  undone: (typeof UNDONE_FILTERS)[number]["value"];
  pages: number;
};

type Props = {
  filters: ChangeFilters;
  onFilters: (filters: ChangeFilters) => void;
};

export const ChangeList = ({ filters, onFilters }: Props): JSX.Element => {
  const { flow, undone, pages } = filters;
  const flows = useLoad((signal) => listFlows(signal), []);
  const state = useLoad(
    async (signal) => {
      const changes: Change[] = [];
      let hasMore = true;
      for (let page = 0; page < pages && hasMore; page += 1) {
        const before = changes.at(-1)?.created_at;
        const batch = await listChanges(
          {
            limit: PAGE_SIZE,
            ...(flow === "" ? {} : { flow }),
            ...UNDONE_FILTERS.find((item) => item.value === undone)?.query,
            ...(before === undefined ? {} : { before }),
          },
          signal,
        );
        changes.push(...batch);
        hasMore = batch.length === PAGE_SIZE;
      }
      return { changes, hasMore };
    },
    [flow, undone],
  );

  useAutoReload(
    state.status === "error" ? state.retry : state.status === "ready" && !state.reloading ? state.reload : null,
    REFRESH_MS,
  );

  const flowNames = flows.status === "ready" ? flows.data.map((item) => item.name) : [];

  return (
    <Stack gap="md" maw={960}>
      <Group gap="md" align="flex-end">
        <NativeSelect
          label="Flow"
          value={flow}
          data={[
            { value: "", label: "All flows" },
            ...[...flowNames, LIBRARY_FLOW].map((name) => ({ value: name, label: flowName(name) })),
          ]}
          onChange={(event) => {
            onFilters({ ...filters, flow: event.currentTarget.value, pages: 1 });
          }}
        />
        <NativeSelect
          label="Show"
          value={undone}
          data={UNDONE_FILTERS.map(({ value, label }) => ({ value, label }))}
          onChange={(event) => {
            const next = UNDONE_FILTERS.find((item) => item.value === event.currentTarget.value);
            if (next !== undefined) {
              onFilters({ ...filters, undone: next.value, pages: 1 });
            }
          }}
        />
        {state.status === "ready" && state.reloading && <Loader size="sm" aria-label="Refreshing" />}
      </Group>
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          {state.data.changes.length === 0 && (
            <EmptyState
              icon={<IconHistory aria-hidden />}
              title="No changes to show"
              text="Changes the system makes to your knowledge appear here, ready to be undone."
            />
          )}
          {groupByDay(state.data.changes.map((change) => change.created_at)).map((group) => (
            <Stack key={group.label} gap="sm" component="section">
              <Title order={3} size="h4">
                {group.label}
              </Title>
              {state.data.changes.slice(group.start, group.end).map((change) => (
                <ChangeCard key={change.id} change={change} showRun />
              ))}
            </Stack>
          ))}
          {state.data.hasMore && (
            <Button
              variant="default"
              loading={state.reloading}
              onClick={() => {
                onFilters({ ...filters, pages: pages + 1 });
                state.reload();
              }}
            >
              Load older
            </Button>
          )}
        </>
      )}
    </Stack>
  );
};
