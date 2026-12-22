import { Alert, Anchor, Box, Button, Code, Group, List, Paper, Stack, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, undoChange } from "../api";
import { hrefFor } from "../route";
import type { Change } from "../types";
import { ConfirmButton } from "../ui/ConfirmButton";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import { ChangeDiff } from "./ChangeDiff";
import { flowName } from "./labels";

const SHORT_SHA_LENGTH = 7;
const LIBRARY_FLOW = "library";

type Props = {
  change: Change;
  showRun: boolean;
};

export const ChangeCard = ({ change, showRun }: Props): JSX.Element => {
  const [result, setResult] = useState<Change | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [diffOpen, setDiffOpen] = useState(false);
  const [diffRequested, setDiffRequested] = useState(false);
  const undoneAt = change.undone_at ?? result?.undone_at ?? null;

  const undo = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      setResult(await undoChange(change.id));
      notifications.show({ color: "green", title: "Change undone", message: change.summary });
    } catch (undoError: unknown) {
      setError(errorMessage(undoError));
    }
    setBusy(false);
  };

  return (
    <Paper withBorder p="md" component="article" aria-label={change.summary}>
      <Stack gap="sm">
        <Group gap="sm">
          <StatusBadge status={change.kind} />
          {undoneAt !== null && <StatusBadge status="undone" />}
          <Text c="dimmed" size="sm">
            {showRun && `${flowName(change.flow)} · `}
            <RelativeTime value={change.created_at} />
          </Text>
        </Group>
        <Box>
          <Text fw={600} style={{ overflowWrap: "anywhere" }}>
            {change.summary}
          </Text>
          <Text c="dimmed">{change.reason}</Text>
        </Box>
        <List listStyleType="none" spacing={4} aria-label="Affected files">
          {change.paths.map((path) => (
            <List.Item key={path}>
              <Anchor
                href={hrefFor({ section: "knowledge", page: "files", path })}
                size="sm"
                ff="monospace"
                style={{ overflowWrap: "anywhere" }}
              >
                {path}
              </Anchor>
            </List.Item>
          ))}
        </List>
        {error !== null && (
          <Alert color="red" title="This change could not be undone">
            {error}
          </Alert>
        )}
        <Group justify="space-between" gap="sm">
          <Group gap="sm">
            <Button
              variant="default"
              aria-expanded={diffOpen}
              onClick={() => {
                setDiffRequested(true);
                setDiffOpen(!diffOpen);
              }}
            >
              {diffOpen ? "Hide diff" : "Show diff"}
            </Button>
            {undoneAt === null ? (
              <ConfirmButton
                label="Undo"
                title="Undo this change?"
                message={`This reverts "${change.summary}" with a new commit.`}
                confirmLabel="Undo change"
                danger
                loading={busy}
                onConfirm={() => {
                  void undo();
                }}
              />
            ) : (
              <Text size="sm">
                Undone <RelativeTime value={undoneAt} />
              </Text>
            )}
          </Group>
          <Group gap="md">
            {showRun && change.flow !== LIBRARY_FLOW && (
              <Anchor size="sm" href={hrefFor({ section: "activity", id: change.run_id })}>
                View run
              </Anchor>
            )}
            <Code fz="sm">{change.commit_sha.slice(0, SHORT_SHA_LENGTH)}</Code>
          </Group>
        </Group>
        {diffRequested && (
          <Box hidden={!diffOpen}>
            <ChangeDiff id={change.id} />
          </Box>
        )}
      </Stack>
    </Paper>
  );
};
