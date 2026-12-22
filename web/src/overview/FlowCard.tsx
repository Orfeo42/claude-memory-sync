import { Anchor, Badge, Button, Card, Group, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState, useSyncExternalStore } from "react";
import type { JSX } from "react";
import { ApiError, errorMessage, runFlow } from "../api";
import { hrefFor } from "../route";
import type { OverviewFlow } from "../types";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import { flowText } from "./flowNames";

const CONFLICT = 409;
const TICK_MS = 10_000;
const DUE_MS = 60_000;

const subscribe = (onTick: () => void): (() => void) => {
  const timer = window.setInterval(onTick, TICK_MS);
  return () => {
    window.clearInterval(timer);
  };
};

const currentTick = (): number => Math.floor(Date.now() / TICK_MS) * TICK_MS;

type Props = {
  flow: OverviewFlow;
  onRan: () => void;
};

export const FlowCard = ({ flow, onRan }: Props): JSX.Element => {
  const [starting, setStarting] = useState(false);
  const { title, description } = flowText(flow.name);
  const now = useSyncExternalStore(subscribe, currentTick);
  const due = flow.next_run !== null && new Date(flow.next_run).getTime() - now < DUE_MS;

  const run = async (): Promise<void> => {
    setStarting(true);
    try {
      await runFlow(flow.name);
      notifications.show({ color: "green", message: `${title} started` });
    } catch (error: unknown) {
      const busy = error instanceof ApiError && error.status === CONFLICT;
      notifications.show({
        color: busy ? "yellow" : "red",
        message: busy ? `${title} is already running` : errorMessage(error),
      });
    }
    setStarting(false);
    onRan();
  };

  return (
    <Card withBorder component="article" aria-label={title}>
      <Stack gap="sm" h="100%" justify="space-between" align="flex-start">
        <Stack gap={4}>
          <Title order={4}>{title}</Title>
          <Text c="dimmed">{description}</Text>
        </Stack>
        <Stack gap="xs">
          {flow.running && (
            <Badge variant="dot" color="blue">
              running now
            </Badge>
          )}
          {flow.last_run === null ? (
            <Text>Never run</Text>
          ) : (
            <Group gap="sm">
              <Text>Last run</Text>
              <StatusBadge status={flow.last_run.status} />
              <Text>
                <RelativeTime value={flow.last_run.started_at} />
              </Text>
              <Anchor
                href={hrefFor({ section: "activity", id: flow.last_run.id })}
                aria-label={`Open the last ${title} run`}
              >
                Open
              </Anchor>
            </Group>
          )}
          <Text>
            {flow.next_run === null && "Not scheduled"}
            {due && "Next run: due now"}
            {flow.next_run !== null && !due && (
              <>
                Next run <RelativeTime value={flow.next_run} />
              </>
            )}
          </Text>
        </Stack>
        <Button
          variant="default"
          disabled={flow.running}
          loading={starting}
          aria-label={`Run ${title} now`}
          onClick={() => {
            void run();
          }}
        >
          Run now
        </Button>
      </Stack>
    </Card>
  );
};
