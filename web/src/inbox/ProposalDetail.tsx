import { Accordion, Alert, Badge, Button, Group, Loader, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconAlertCircle } from "@tabler/icons-react";
import { useState } from "react";
import type { Dispatch, JSX, SetStateAction } from "react";
import { decideProposal, errorMessage, retryProposal } from "../api";
import type { DecideResult, Model, ProposalDetail as Detail } from "../types";
import { flowName } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import { Discussion } from "./Discussion";
import type { Chats } from "./Discussion";
import classes from "./Inbox.module.css";
import { displayName, isRunning } from "./proposal";
import { ProposalFileCard } from "./ProposalFileCard";
import { RejectButton } from "./RejectButton";

type Action = "approve" | "reject" | "retry";

const VERBS: Record<Action, string> = {
  approve: "approved",
  reject: "rejected",
  retry: "retried",
};

type Props = {
  detail: Detail;
  chats: Chats;
  setChats: Dispatch<SetStateAction<Chats>>;
  model: Model;
  onModelChange: (model: Model) => void;
  onDecided: (id: string) => void;
  onChanged: () => void;
};

export const ProposalDetail = ({
  detail,
  chats,
  setChats,
  model,
  onModelChange,
  onDecided,
  onChanged,
}: Props): JSX.Element => {
  const [busy, setBusy] = useState<Action | null>(null);
  const { proposal, events } = detail;

  const run = async (action: Action, reason: string): Promise<void> => {
    setBusy(action);
    try {
      const result: DecideResult =
        action === "retry"
          ? await retryProposal(proposal.id)
          : await decideProposal(proposal.id, action, reason);
      notifications.show({
        color: "green",
        title: displayName(proposal.name),
        message: `Proposal ${VERBS[action]}${result.apply_started ? ", apply started" : ""}`,
      });
      if (action === "retry") {
        onChanged();
      } else {
        onDecided(proposal.id);
      }
    } catch (error: unknown) {
      notifications.show({ color: "red", title: "Action failed", message: errorMessage(error) });
      onChanged();
    }
    setBusy(null);
  };

  return (
    <Stack gap="lg" component="article" aria-label={displayName(proposal.name)}>
      <div className={classes.header}>
        <Group justify="space-between" align="flex-start" gap="sm">
          <Stack gap={6} className={classes.title}>
            <Title order={3}>{displayName(proposal.name)}</Title>
            <Group gap="xs">
              <StatusBadge status={proposal.status} />
              <Badge variant="outline">{proposal.kind}</Badge>
              <Text size="sm" c="dimmed">
                <RelativeTime value={proposal.created_at} />
                {` · from ${flowName(proposal.source_flow)}`}
              </Text>
            </Group>
          </Stack>
          {proposal.status === "pending" && (
            <Group gap="sm">
              <RejectButton
                title="Reject this proposal"
                confirmLabel="Reject proposal"
                loading={busy === "reject"}
                disabled={busy !== null}
                onReject={(reason) => {
                  void run("reject", reason);
                }}
              />
              <Button
                size="md"
                loading={busy === "approve"}
                disabled={busy !== null}
                onClick={() => {
                  void run("approve", "");
                }}
              >
                Approve
              </Button>
            </Group>
          )}
          {proposal.status === "failed" && (
            <Button
              size="md"
              loading={busy === "retry"}
              onClick={() => {
                void run("retry", "");
              }}
            >
              Retry
            </Button>
          )}
        </Group>
      </div>
      {typeof proposal.error === "string" && (
        <Alert color="red" title="Applying failed" icon={<IconAlertCircle aria-hidden />}>
          {proposal.error}
        </Alert>
      )}
      {isRunning(proposal) && (
        <Group gap="sm" role="status">
          <Loader size="sm" />
          <Text>Applying the change. This page updates by itself.</Text>
        </Group>
      )}
      {proposal.reason !== undefined && proposal.reason !== "" && (
        <Stack gap="xs" component="section">
          <Title order={4}>Why</Title>
          <Text className={classes.prose}>{proposal.reason}</Text>
        </Stack>
      )}
      <Stack gap="sm" component="section">
        <Title order={4}>Files</Title>
        {(proposal.files ?? []).map((file) => (
          <ProposalFileCard key={file.target_path} file={file} />
        ))}
      </Stack>
      {proposal.status === "pending" && (
        <Discussion
          proposalId={proposal.id}
          chat={chats[proposal.id]}
          setChats={setChats}
          model={model}
          onModelChange={onModelChange}
          onRevised={onChanged}
        />
      )}
      <Accordion variant="contained">
        <Accordion.Item value="history">
          <Accordion.Control>History ({events.length})</Accordion.Control>
          <Accordion.Panel>
            <Stack gap="xs" component="ul" className={classes.items}>
              {events.map((event) => (
                <Text component="li" size="sm" key={event.id}>
                  <RelativeTime value={event.at} />
                  {` · ${event.from_status ?? "new"} → ${event.to_status} by ${event.actor}`}
                  {typeof event.note === "string" && event.note !== "" ? ` · ${event.note}` : ""}
                </Text>
              ))}
            </Stack>
          </Accordion.Panel>
        </Accordion.Item>
      </Accordion>
    </Stack>
  );
};
