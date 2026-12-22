import { Alert, Button, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import type { JSX } from "react";

type Props = {
  message: string;
  onRetry: () => void;
};

export const ErrorState = ({ message, onRetry }: Props): JSX.Element => (
  <Alert color="red" title="Something went wrong" icon={<IconAlertCircle aria-hidden />}>
    <Stack gap="sm" align="flex-start">
      <Text>{message}</Text>
      <Button variant="default" onClick={onRetry}>
        Retry
      </Button>
    </Stack>
  </Alert>
);
