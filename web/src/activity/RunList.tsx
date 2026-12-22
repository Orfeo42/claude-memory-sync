import { Button, Group, Loader, NativeSelect, Paper, Stack, Switch, Title } from "@mantine/core";
import { IconHistory } from "@tabler/icons-react";
import type { JSX } from "react";
import { listFlows, listRuns } from "../api";
import type { Run, RunStatus } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import { flowName } from "../ui/names";
import { RunRow } from "./RunRow";
import { groupByDay } from "./time";

const PAGE_SIZE = 50;
const REFRESH_MS = 30_000;
const RUN_STATUSES: readonly RunStatus[] = [
  "running",
  "succeeded",
  "failed",
  "partial",
  "interrupted",
];

export type RunFilters = {
  flow: string;
  status: string;
  hideIdle: boolean;
  pages: number;
};

type Props = {
  filters: RunFilters;
  selected: string | null;
  onFilters: (filters: RunFilters) => void;
  onOpen: () => void;
};

export const RunList = ({ filters, selected, onFilters, onOpen }: Props): JSX.Element => {
  const { flow, status, hideIdle, pages } = filters;
  const flows = useLoad((signal) => listFlows(signal), []);
  const state = useLoad(
    async (signal) => {
      const runs: Run[] = [];
      let hasMore = true;
      for (let page = 0; page < pages && hasMore; page += 1) {
        const before = runs.at(-1)?.started_at;
        const batch = await listRuns(
          {
            limit: PAGE_SIZE,
            ...(flow === "" ? {} : { flow }),
            ...(status === "" ? {} : { status }),
            ...(hideIdle ? { hideIdle } : {}),
            ...(before === undefined ? {} : { before }),
          },
          signal,
        );
        runs.push(...batch);
        hasMore = batch.length === PAGE_SIZE;
      }
      return { runs, hasMore };
    },
    [flow, status, hideIdle],
  );

  useAutoReload(
    state.status === "error" ? state.retry : state.status === "ready" && !state.reloading ? state.reload : null,
    REFRESH_MS,
  );

  const flowNames = flows.status === "ready" ? flows.data.map((item) => item.name) : [];

  return (
    <Stack gap="md">
      <Group gap="md" align="flex-end">
        <NativeSelect
          label="Flow"
          value={flow}
          data={[
            { value: "", label: "All flows" },
            ...flowNames.map((name) => ({ value: name, label: flowName(name) })),
          ]}
          onChange={(event) => {
            onFilters({ ...filters, flow: event.currentTarget.value, pages: 1 });
          }}
        />
        <NativeSelect
          label="Status"
          value={status}
          data={[
            { value: "", label: "Any status" },
            ...RUN_STATUSES.map((value) => ({ value, label: value })),
          ]}
          onChange={(event) => {
            onFilters({ ...filters, status: event.currentTarget.value, pages: 1 });
          }}
        />
        {state.status === "ready" && state.reloading && <Loader size="sm" aria-label="Refreshing" />}
      </Group>
      <Switch
        size="md"
        label="Hide runs that did nothing"
        checked={hideIdle}
        onChange={(event) => {
          onFilters({ ...filters, hideIdle: event.currentTarget.checked, pages: 1 });
        }}
      />
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          {state.data.runs.length === 0 && (
            <EmptyState
              icon={<IconHistory aria-hidden />}
              title="No runs to show"
              text={
                hideIdle
                  ? "No run matching these filters did anything. Turn off hiding to see every run."
                  : "No run matches these filters."
              }
            />
          )}
          {groupByDay(state.data.runs.map((run) => run.started_at)).map((group) => (
            <Stack key={group.label} gap="xs" component="section">
              <Title order={3} size="h4">
                {group.label}
              </Title>
              <Paper withBorder style={{ overflow: "hidden" }}>
                {state.data.runs.slice(group.start, group.end).map((run) => (
                  <RunRow key={run.id} run={run} selected={run.id === selected} onOpen={onOpen} />
                ))}
              </Paper>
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
