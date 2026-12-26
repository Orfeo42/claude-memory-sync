import { Group, NavLink, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { Run } from "../types";
import { StatusBadge } from "../ui/StatusBadge";
import { flowName } from "../ui/names";
import classes from "./ActivityPage.module.css";
import { summaryParts, triggerName } from "./labels";
import { formatClock, formatDuration } from "./time";

const SCHEDULE_TRIGGER = "schedule";

type Props = {
  run: Run;
  selected: boolean;
  onOpen: () => void;
};

export const RunRow = ({ run, selected, onOpen }: Props): JSX.Element => {
  const parts = summaryParts(run);
  const quiet = run.status === "succeeded" && parts.length === 0;
  return (
    <NavLink
      className={classes.row}
      href={hrefFor({ section: "activity", view: "runs", id: run.id })}
      active={selected}
      aria-current={selected ? "true" : undefined}
      onClick={onOpen}
      label={
        <Group gap="sm">
          <Text fw={600} span>
            {flowName(run.flow)}
          </Text>
          <StatusBadge status={run.status} />
        </Group>
      }
      description={
        <Stack component="span" gap={2}>
          {parts.length > 0 && (
            <Text span size="md" c="var(--mantine-color-text)">
              {parts.join(" · ")}
            </Text>
          )}
          {quiet && <Text span>Nothing changed</Text>}
          {run.error !== null && run.error !== undefined && (
            <Text span c="var(--mantine-color-error)" lineClamp={2}>
              {run.error}
            </Text>
          )}
          {run.trigger !== SCHEDULE_TRIGGER && <Text span>{triggerName(run.trigger)}</Text>}
        </Stack>
      }
      rightSection={
        <Stack component="span" gap={2} align="flex-end">
          <Text span size="sm" fw={500}>
            {formatClock(run.started_at)}
          </Text>
          <Text span size="sm" c="dimmed">
            {formatDuration(run.started_at, run.finished_at)}
          </Text>
        </Stack>
      }
    />
  );
};
