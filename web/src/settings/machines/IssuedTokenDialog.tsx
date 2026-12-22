import { Button, Code, Group, Modal, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage } from "../../api";

type Props = {
  machine: string;
  token: string;
  onClose: () => void;
};

export const IssuedTokenDialog = ({ machine, token, onClose }: Props): JSX.Element => {
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(token);
      setCopied(true);
      setError(null);
    } catch (copyError: unknown) {
      setError(errorMessage(copyError));
    }
  };

  return (
    <Modal
      opened
      size="lg"
      title={`Token for ${machine}`}
      onClose={onClose}
      closeOnClickOutside={false}
      closeOnEscape={false}
      withCloseButton={false}
    >
      <Stack>
        <Text fw={600}>This token is shown only once. Copy it before you close.</Text>
        <Code block fz="md" aria-label="Token" style={{ whiteSpace: "pre-wrap", wordBreak: "break-all" }}>
          {token}
        </Code>
        <Text>
          On {machine}, put it in <Code fz="sm">{"/etc/claude-memory-agent/<user>.env"}</Code> as{" "}
          <Code fz="sm">MEMORY_TOKEN</Code>, then restart the agent:
        </Text>
        <Code block fz="sm" style={{ whiteSpace: "pre-wrap" }}>
          {"sudo systemctl restart claude-memory-agent@<user>.service"}
        </Code>
        {error !== null ? (
          <Text c="var(--mantine-color-error)" role="alert">
            {error}
          </Text>
        ) : null}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            Close
          </Button>
          <Button
            onClick={() => {
              void copy();
            }}
          >
            {copied ? "Copied" : "Copy token"}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};
