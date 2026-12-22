import { Alert, Button, Group, Text } from "@mantine/core";
import type { JSX } from "react";

type Props = {
  error: string | null;
  onRetry: () => void;
};

export const ReloadAlert = ({ error, onRetry }: Props): JSX.Element | null =>
  error === null ? null : (
    <Alert color="yellow" title="Could not refresh, showing older data" mb="md">
      <Group justify="space-between" gap="sm">
        <Text>{error}</Text>
        <Button variant="default" onClick={onRetry}>
          Retry
        </Button>
      </Group>
    </Alert>
  );
