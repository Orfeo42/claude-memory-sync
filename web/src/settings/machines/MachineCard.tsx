import { Accordion, Badge, Button, Group, Paper, Stack, Text, Title } from "@mantine/core";
import { useId } from "react";
import type { JSX } from "react";
import type { SyncAccess, SyncMachine } from "../../types";
import { CodePath } from "../../ui/CodePath";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { RelativeTime } from "../../ui/RelativeTime";
import { isActive, replaceMessage } from "./access";
import { RootLists } from "./RootLists";

const CONFLICTS = {
  local: "This machine wins: a local edit is kept until the server has processed it.",
  remote: "The server wins: its version replaces a file changed on both sides.",
};

type Props = {
  machine: SyncMachine;
  busy: boolean;
  onIssue: (name: string) => void;
  onRevoke: (name: string, accessId: string) => void;
};

const TokenState = ({ access }: { access: SyncAccess | null }): JSX.Element => {
  if (access === null) {
    return <Badge variant="dot" color="orange">No token</Badge>;
  }
  if (access.revoked_at !== null) {
    return (
      <Group gap="xs">
        <Badge variant="dot" color="red">Revoked</Badge>
        <RelativeTime value={access.revoked_at} />
      </Group>
    );
  }
  return (
    <Group gap="xs">
      <Badge variant="dot" color="green">Active</Badge>
      <Text span>
        since <RelativeTime value={access.rotated_at ?? access.created_at} />
      </Text>
    </Group>
  );
};

export const MachineCard = ({ machine, busy, onIssue, onRevoke }: Props): JSX.Element => {
  const headingId = useId();
  const active = isActive(machine.access) ? machine.access : null;
  const hidden = machine.unused - machine.unused_sample.length;

  return (
    <Paper component="section" withBorder p="lg" aria-labelledby={headingId}>
      <Stack gap="md" h="100%">
        <Group justify="space-between" gap="sm">
          <Title order={3} id={headingId} style={{ overflowWrap: "anywhere" }}>
            {machine.id}
          </Title>
          <TokenState access={machine.access} />
        </Group>
        <Stack gap={4}>
          <Text>
            Last push:{" "}
            {machine.last_push === null ? "never" : <RelativeTime value={machine.last_push} />}
          </Text>
          <Text>{`Files sent: ${String(machine.sent)}`}</Text>
          <Text>{`Sent but not used by the server: ${String(machine.unused)}`}</Text>
          {machine.has_lists ? null : (
            <Text>Old agent: it does not report its send and receive lists.</Text>
          )}
          {machine.lists === undefined ? null : (
            <Text c="dimmed">{CONFLICTS[machine.lists.conflict]}</Text>
          )}
        </Stack>
        {machine.unused > 0 || machine.lists !== undefined ? (
          <Accordion multiple variant="contained">
            {machine.unused > 0 ? (
              <Accordion.Item value="unused">
                <Accordion.Control>Files not used</Accordion.Control>
                <Accordion.Panel>
                  <Stack gap="xs" align="flex-start">
                    {machine.unused_sample.map((path) => (
                      <CodePath key={path} path={path} />
                    ))}
                    {hidden > 0 ? <Text c="dimmed">{`and ${String(hidden)} more`}</Text> : null}
                  </Stack>
                </Accordion.Panel>
              </Accordion.Item>
            ) : null}
            {machine.lists === undefined ? null : (
              <Accordion.Item value="lists">
                <Accordion.Control>Send and receive lists</Accordion.Control>
                <Accordion.Panel>
                  <RootLists roots={machine.lists.roots} />
                </Accordion.Panel>
              </Accordion.Item>
            )}
          </Accordion>
        ) : null}
        <Group gap="sm" mt="auto">
          {active === null ? (
            <Button
              variant="default"
              disabled={busy}
              onClick={() => {
                onIssue(machine.id);
              }}
            >
              New token
            </Button>
          ) : (
            <>
              <ConfirmButton
                label="New token"
                confirmLabel="Confirm new token"
                title="Replace the token?"
                message={replaceMessage(machine.id)}
                danger
                disabled={busy}
                onConfirm={() => {
                  onIssue(machine.id);
                }}
              />
              <ConfirmButton
                label="Revoke"
                confirmLabel="Confirm revoke"
                title="Revoke the token?"
                message={`The token of ${machine.id} stops working and the machine can no longer sync.`}
                danger
                disabled={busy}
                onConfirm={() => {
                  onRevoke(machine.id, active.id);
                }}
              />
            </>
          )}
        </Group>
      </Stack>
    </Paper>
  );
};
