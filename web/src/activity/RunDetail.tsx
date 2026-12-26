import { Alert, Button, Group, Stack, Text, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { getRun } from "../api";
import { hrefFor } from "../route";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { RelativeTime } from "../ui/RelativeTime";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { StatusBadge } from "../ui/StatusBadge";
import { flowName } from "../ui/names";
import { useLoad } from "../ui/useLoad";
import { formatTime } from "../format";
import { ChangeCard } from "./ChangeCard";
import { summaryParts, triggerName } from "./labels";
import { StepItem } from "./StepItem";
import { formatDuration } from "./time";

const REFRESH_MS = 30_000;
const SHORT_STEP_LIST = 10;

type Props = {
  id: string;
};

export const RunDetail = ({ id }: Props): JSX.Element => {
  const state = useLoad((signal) => getRun(id, signal), [id]);
  const [allSteps, setAllSteps] = useState(false);

  useAutoReload(
    state.status === "ready" && !state.reloading && state.data.run.status === "running"
      ? state.reload
      : null,
    REFRESH_MS,
  );

  const back = (
    <Button
      component="a"
      href={hrefFor({ section: "activity", view: "runs", id: null })}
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

  const { run, changes, steps } = state.data;
  const parts = summaryParts(run);
  const collapsible = steps.length > SHORT_STEP_LIST;
  const shownSteps =
    collapsible && !allSteps
      ? steps.filter((step) => step.status === "failed" || step.status === "lossy")
      : steps;

  return (
    <Stack gap="lg">
      {back}
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      <Stack gap={4}>
        <Group gap="sm">
          <Title order={3}>{flowName(run.flow)}</Title>
          <StatusBadge status={run.status} />
        </Group>
        <Text c="dimmed">
          {formatTime(run.started_at)} (<RelativeTime value={run.started_at} />)
        </Text>
        <Text c="dimmed">
          {formatDuration(run.started_at, run.finished_at)} · {triggerName(run.trigger)}
        </Text>
        <Text size="lg">{parts.length === 0 ? "No counted changes" : parts.join(" · ")}</Text>
      </Stack>
      {run.error !== null && run.error !== undefined && (
        <Alert color="red" title="Error">
          <Text style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{run.error}</Text>
        </Alert>
      )}
      {changes.length > 0 && (
        <Stack gap="sm" component="section">
          <Title order={4}>Changes</Title>
          {changes.map((change) => (
            <ChangeCard key={change.id} change={change} showRun={false} />
          ))}
        </Stack>
      )}
      <Stack gap="sm" component="section">
        <Title order={4}>Steps</Title>
        {steps.length === 0 && <Text c="dimmed">No steps recorded.</Text>}
        {shownSteps.length > 0 && (
          <Stack gap="xs" component="ol" m={0} p={0}>
            {shownSteps.map((step) => (
              <StepItem key={step.id} step={step} />
            ))}
          </Stack>
        )}
        {collapsible && (
          <Button
            variant="default"
            aria-expanded={allSteps}
            style={{ alignSelf: "flex-start" }}
            onClick={() => {
              setAllSteps(!allSteps);
            }}
          >
            {allSteps ? "Show fewer steps" : `Show all ${String(steps.length)} steps`}
          </Button>
        )}
      </Stack>
    </Stack>
  );
};
