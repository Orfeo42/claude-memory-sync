import { Anchor, Badge, Button, Code, Group, Paper, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useId, useState } from "react";
import type { JSX } from "react";
import { ApiError, errorMessage, resetSchedule, runFlow } from "../../api";
import { hrefFor } from "../../route";
import { hasDraft } from "../../session";
import type { Flow } from "../../types";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { RelativeTime } from "../../ui/RelativeTime";
import { StatusBadge } from "../../ui/StatusBadge";
import { flowDescription, flowName } from "../../ui/names";
import { describeCron } from "./cron";
import { ScheduleEditor } from "./ScheduleEditor";

const ALREADY_RUNNING = 409;

type Props = {
  flow: Flow;
  nextRun: string | null | undefined;
  variant: "list" | "page";
  onChanged: () => void;
};

export const FlowCard = ({ flow, nextRun, variant, onChanged }: Props): JSX.Element => {
  const headingId = useId();
  const [editing, setEditing] = useState(() => hasDraft(`schedule:${flow.name}`));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const name = flowName(flow.name);
  const lastRun = flow.last_run ?? null;
  const flowHref = hrefFor({ section: "settings", page: "flows", flow: flow.name });

  const run = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      await runFlow(flow.name);
      notifications.show({ color: "green", message: `${name} started` });
    } catch (runError: unknown) {
      setError(
        runError instanceof ApiError && runError.status === ALREADY_RUNNING
          ? `${name} is already running`
          : errorMessage(runError),
      );
    }
    setBusy(false);
    onChanged();
  };

  const reset = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      await resetSchedule(flow.name);
      setEditing(false);
      notifications.show({ color: "green", message: `${name} schedule reset to default` });
      onChanged();
    } catch (resetError: unknown) {
      setError(errorMessage(resetError));
    }
    setBusy(false);
  };

  return (
    <Paper
      component="section"
      withBorder
      p="lg"
      aria-label={variant === "page" ? name : undefined}
      aria-labelledby={variant === "list" ? headingId : undefined}
    >
      <Stack gap="md" h="100%">
        {variant === "list" ? (
          <Stack gap={4}>
            <Group justify="space-between" gap="sm">
              <Title order={3} id={headingId}>
                <Anchor inherit href={flowHref}>
                  {name}
                </Anchor>
              </Title>
              {flow.running ? <StatusBadge status="running" /> : null}
            </Group>
            <Text c="dimmed">{flowDescription(flow.name)}</Text>
          </Stack>
        ) : null}
        {variant === "page" && flow.running ? (
          <Group>
            <StatusBadge status="running" />
          </Group>
        ) : null}
        <Stack gap={4} align="flex-start">
          <Text size="xl" fw={700}>
            {describeCron(flow.schedule)}
          </Text>
          <Group gap="sm">
            <Code fz="sm">{flow.schedule}</Code>
            {flow.schedule === flow.default_schedule ? null : (
              <Badge variant="light">Changed from default</Badge>
            )}
          </Group>
          {flow.schedule === flow.default_schedule ? null : (
            <Text c="dimmed">{`Default: ${describeCron(flow.default_schedule)}`}</Text>
          )}
        </Stack>
        <Stack gap={4}>
          <Text>
            Next run:{" "}
            {nextRun === undefined || nextRun === null ? (
              "not known"
            ) : (
              <RelativeTime value={nextRun} />
            )}
          </Text>
          <Group gap="xs">
            <Text>Last run:</Text>
            {lastRun === null ? (
              <Text>never</Text>
            ) : (
              <>
                <StatusBadge status={lastRun.status} />
                <RelativeTime value={lastRun.started_at} />
                <Anchor
                  href={hrefFor({ section: "activity", view: "runs", id: lastRun.id })}
                  aria-label={`Open the last ${name} run`}
                >
                  Open
                </Anchor>
              </>
            )}
          </Group>
        </Stack>
        {editing ? (
          <ScheduleEditor
            flow={flow}
            onClose={() => {
              setEditing(false);
            }}
            onSaved={() => {
              setEditing(false);
              onChanged();
            }}
          />
        ) : null}
        {error !== null ? (
          <Text c="var(--mantine-color-error)" role="alert">
            {error}
          </Text>
        ) : null}
        <Group gap="sm" mt="auto">
          <Button
            variant="light"
            disabled={flow.running}
            loading={busy}
            aria-label={`Run ${name} now`}
            onClick={() => {
              void run();
            }}
          >
            Run now
          </Button>
          {editing ? null : (
            <Button
              variant="default"
              aria-label={`Edit ${name} schedule`}
              onClick={() => {
                setError(null);
                setEditing(true);
              }}
            >
              Edit schedule
            </Button>
          )}
          {flow.schedule === flow.default_schedule ? null : (
            <ConfirmButton
              label="Reset to default"
              title={`Reset the ${name} schedule?`}
              message={`It will run on the default schedule: ${describeCron(flow.default_schedule)}.`}
              disabled={busy}
              onConfirm={() => {
                void reset();
              }}
            />
          )}
          {variant === "list" ? (
            <Anchor href={flowHref} aria-label={`Open flow ${name}`}>
              Open flow
            </Anchor>
          ) : null}
        </Group>
      </Stack>
    </Paper>
  );
};
