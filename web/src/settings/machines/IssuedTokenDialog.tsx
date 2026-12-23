import { Button, Code, CopyButton, Group, Modal, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage } from "../../api";

const ENV_FILE = "/etc/claude-memory-agent/<user>.env";
const TOKEN_LINE = "MEMORY_TOKEN=<the token above>";
const NEW_ENV_LINES = [
  "MEMORY_SERVER_URL=<sync address of this deployment>",
  TOKEN_LINE,
  "MEMORY_SLUG_PREFIX=<slug of the home folder, for example -home-alice>",
].join("\n");
const RESTART_COMMAND = "sudo systemctl restart claude-memory-agent@<user>.service";
const START_COMMANDS = [
  "sudo systemctl enable claude-memory-agent@<user>.service",
  RESTART_COMMAND,
].join("\n");

const CopyBlock = ({ text, label }: { text: string; label: string }): JSX.Element => (
  <Stack gap={4} align="flex-end">
    <Code block fz="sm" w="100%" style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
      {text}
    </Code>
    <CopyButton value={text}>
      {({ copied, copy }) => (
        <Button variant="default" size="compact-md" aria-label={label} onClick={copy}>
          {copied ? "Copied" : "Copy"}
        </Button>
      )}
    </CopyButton>
  </Stack>
);

type Props = {
  machine: string;
  token: string;
  added: boolean;
  onClose: () => void;
};

export const IssuedTokenDialog = ({
  machine,
  token,
  added,
  onClose,
}: Props): JSX.Element => {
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
          {added ? `On ${machine}, create ` : `On ${machine}, replace the token in `}
          <Code fz="sm">{ENV_FILE}</Code>
          {added ? " (mode 600, owned by root) with these lines, filling in each value:" : ":"}
        </Text>
        <CopyBlock
          text={added ? NEW_ENV_LINES : TOKEN_LINE}
          label={added ? "Copy the env file lines" : "Copy the token line"}
        />
        <Text>{added ? "Then enable and restart the agent:" : "Then restart the agent:"}</Text>
        <CopyBlock
          text={added ? START_COMMANDS : RESTART_COMMAND}
          label={added ? "Copy the commands" : "Copy the command"}
        />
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
