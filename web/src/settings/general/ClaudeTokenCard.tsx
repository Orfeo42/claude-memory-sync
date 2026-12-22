import { Badge, Button, Group, Paper, Stack, Text, TextInput, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useId, useState } from "react";
import type { JSX } from "react";
import { clearToken, errorMessage, saveToken } from "../../api";
import type { TokenStatus } from "../../types";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { RelativeTime } from "../../ui/RelativeTime";

export const ClaudeTokenCard = ({ initial }: { initial: TokenStatus }): JSX.Element => {
  const headingId = useId();
  const [token, setToken] = useState(initial);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const savedAt = token.updated_at ?? null;

  const save = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      setToken(await saveToken(input.trim()));
      setInput("");
      notifications.show({ color: "green", message: "Claude token saved" });
    } catch (saveError: unknown) {
      setError(errorMessage(saveError));
    }
    setBusy(false);
  };

  const clear = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      setToken(await clearToken());
      notifications.show({ color: "green", message: "Saved token removed" });
    } catch (clearError: unknown) {
      setError(errorMessage(clearError));
    }
    setBusy(false);
  };

  return (
    <Paper component="section" withBorder p="lg" aria-labelledby={headingId}>
      <Stack gap="md">
        <Group justify="space-between" gap="sm">
          <Title order={3} id={headingId}>
            Claude token
          </Title>
          <Group gap="sm">
            <Badge variant="dot" color={token.set ? "green" : "orange"}>
              {token.set ? "Set" : "Not set"}
            </Badge>
            {savedAt === null ? null : (
              <Text c="dimmed">
                Updated <RelativeTime value={savedAt} />
              </Text>
            )}
          </Group>
        </Group>
        <Text c="dimmed">
          The OAuth token the server uses to run Claude. It can be replaced or cleared, never read
          back.
        </Text>
        {token.set && savedAt === null ? (
          <Text>The token in use comes from the server's environment.</Text>
        ) : null}
        <Group gap="sm" align="flex-end">
          <TextInput
            type="password"
            label="New token"
            autoComplete="off"
            flex="1 1 16rem"
            value={input}
            disabled={busy}
            onChange={(event) => {
              setInput(event.target.value);
            }}
          />
          <Button
            variant="light"
            disabled={input.trim() === ""}
            loading={busy}
            onClick={() => {
              void save();
            }}
          >
            Save token
          </Button>
          {token.set && savedAt !== null ? (
            <ConfirmButton
              label="Clear token"
              title="Clear the Claude token?"
              message="The saved token is removed. The server then uses its own start-up token if it has one; otherwise Claude cannot run until you save a new one."
              danger
              disabled={busy}
              onConfirm={() => {
                void clear();
              }}
            />
          ) : null}
        </Group>
        {error !== null ? (
          <Text c="var(--mantine-color-error)" role="alert">
            {error}
          </Text>
        ) : null}
      </Stack>
    </Paper>
  );
};
