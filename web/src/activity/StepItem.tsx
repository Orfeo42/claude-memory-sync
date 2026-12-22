import { Code, Group, Paper, Stack, Text, Tooltip } from "@mantine/core";
import type { JSX } from "react";
import type { Step } from "../types";
import { StatusBadge } from "../ui/StatusBadge";
import classes from "./ActivityPage.module.css";
import { stepName } from "./labels";
import { formatDuration } from "./time";

const OUTPUT_HEIGHT = 320;

type Props = {
  step: Step;
};

export const StepItem = ({ step }: Props): JSX.Element => {
  const { name, subject, projectKey } = stepName(step.step);
  const output = step.output_tail ?? "";
  return (
    <Paper component="li" withBorder p="sm">
      <Stack gap={4}>
        <Group justify="space-between" gap="sm">
          <Group gap="sm">
            <Text fw={600}>{name}</Text>
            <StatusBadge status={step.status} />
          </Group>
          <Text size="sm" c="dimmed">
            {formatDuration(step.started_at, step.finished_at)}
          </Text>
        </Group>
        {subject !== null && projectKey === null && (
          <Text size="sm" c="dimmed" style={{ overflowWrap: "anywhere" }}>
            {subject}
          </Text>
        )}
        {subject !== null && projectKey !== null && (
          <Tooltip label={projectKey} events={{ hover: true, focus: true, touch: true }}>
            <Text
              size="sm"
              c="dimmed"
              tabIndex={0}
              style={{ overflowWrap: "anywhere", alignSelf: "flex-start" }}
            >
              {subject}
            </Text>
          </Tooltip>
        )}
        {step.error !== null && step.error !== undefined && (
          <Text c="var(--mantine-color-error)" style={{ overflowWrap: "anywhere" }}>
            {step.error}
          </Text>
        )}
        {output !== "" && (
          <details>
            <summary className={classes.summary}>Output</summary>
            <Code
              block
              fz="sm"
              mt="xs"
              mah={OUTPUT_HEIGHT}
              tabIndex={0}
              style={{ overflow: "auto", whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
            >
              {output}
            </Code>
          </details>
        )}
      </Stack>
    </Paper>
  );
};
