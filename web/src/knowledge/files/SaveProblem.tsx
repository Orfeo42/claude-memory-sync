import { Alert, Button, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import type { Problem } from "./problem";

type Props = {
  problem: Problem;
  reloadLabel: string;
  onReload: () => void;
};

export const SaveProblem = ({ problem, reloadLabel, onReload }: Props): JSX.Element => (
  <Alert color="red" title={problem.title} icon={<IconAlertCircle aria-hidden />}>
    <Stack gap="sm" align="flex-start">
      <Text>{problem.message}</Text>
      {problem.conflict ? (
        <Button variant="default" onClick={onReload}>
          {reloadLabel}
        </Button>
      ) : null}
    </Stack>
  </Alert>
);
