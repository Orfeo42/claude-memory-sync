import { Alert, Badge, Button, Group, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { flushSync } from "react-dom";
import activityClasses from "../activity/ActivityPage.module.css";
import { HabitCaseContent } from "../activity/HabitCaseContent";
import { restoreDraft, toDraft, toText } from "../activity/habitDraft";
import { HabitFields } from "../activity/HabitFields";
import { decideHabitSuggestion, errorMessage } from "../api";
import { hasDraft } from "../session";
import type { HabitSuggestionDetail } from "../types";
import { LeaveGuard } from "../ui/LeaveGuard";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import { useSessionDraft } from "../ui/useSessionDraft";
import classes from "./Inbox.module.css";
import { RejectButton } from "./RejectButton";
import { SUGGESTION_KINDS } from "./suggestion";
import { SuggestionTexts } from "./SuggestionTexts";

const EFFECTS = {
  new: "Approving adds the habit and moves these cases to it. Cases you already checked stay where they are. The trend of the habits that lose cases starts again.",
  definition: "Approving changes the definition. Later corrections are sorted with it, and the habit's trend starts again.",
} as const;

type Props = {
  detail: HabitSuggestionDetail;
  onDecided: (id: string) => void;
  onChanged: () => void;
};

export const SuggestionDetail = ({ detail, onDecided, onChanged }: Props): JSX.Element => {
  const { suggestion, habit, cases, habit_changed: habitChanged } = detail;
  const draftName = `suggestion:${suggestion.id}`;
  const [editing, setEditing] = useState(() => hasDraft(draftName));
  const [draft, setDraft] = useState(() => toDraft(suggestion));
  const [busy, setBusy] = useState<"approve" | "reject" | null>(null);
  const [done, setDone] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const pending = suggestion.status === "pending";
  const edited = JSON.stringify(draft) !== JSON.stringify(toDraft(suggestion));
  const unsaved = pending && !done && edited;

  useSessionDraft(draftName, unsaved ? draft : undefined, (stored) => {
    const restored = restoreDraft(stored, suggestion.instead);
    if (restored !== null) {
      setDraft(restored);
    }
  });

  const decide = async (approve: boolean, reason: string): Promise<void> => {
    setBusy(approve ? "approve" : "reject");
    setFailure(null);
    try {
      await decideHabitSuggestion(suggestion.id, approve, approve && edited ? toText(draft) : null, reason);
      notifications.show({
        color: "green",
        title: suggestion.name,
        message: `Suggestion ${approve ? "approved" : "rejected"}`,
      });
      flushSync(() => {
        setDone(true);
      });
      onDecided(suggestion.id);
    } catch (error: unknown) {
      setFailure(errorMessage(error));
      onChanged();
    }
    setBusy(null);
  };

  return (
    <Stack gap="lg" component="article" aria-label={suggestion.name}>
      <LeaveGuard unsaved={unsaved} />
      <div className={classes.header}>
        <Group justify="space-between" align="flex-start" gap="sm">
          <Stack gap={6} className={classes.title}>
            <Title order={3}>{suggestion.name}</Title>
            <Group gap="xs">
              <StatusBadge status={suggestion.status} />
              <Badge variant="outline">{SUGGESTION_KINDS[suggestion.kind]}</Badge>
              <Text size="sm" c="dimmed">
                <RelativeTime value={suggestion.created_at} />
              </Text>
            </Group>
            {pending && <Text size="sm">{EFFECTS[suggestion.kind]}</Text>}
          </Stack>
          {pending && (
            <Group gap="sm">
              <RejectButton
                title="Reject this suggestion"
                confirmLabel="Reject suggestion"
                loading={busy === "reject"}
                disabled={busy !== null}
                onReject={(reason) => {
                  void decide(false, reason);
                }}
              />
              <Button
                size="md"
                loading={busy === "approve"}
                disabled={busy !== null}
                onClick={() => {
                  void decide(true, "");
                }}
              >
                Approve
              </Button>
            </Group>
          )}
        </Group>
      </div>
      {failure !== null && (
        <Alert color="red" title="The suggestion could not be decided">
          {failure}
        </Alert>
      )}
      {!pending && (
        <Stack gap="xs" component="section">
          <Title order={4}>Decision</Title>
          <Text>
            {suggestion.status === "approved" ? "Approved " : "Rejected "}
            <RelativeTime value={suggestion.decided_at} />
          </Text>
          {suggestion.decided_reason !== "" && (
            <Text className={classes.prose}>{suggestion.decided_reason}</Text>
          )}
        </Stack>
      )}
      {habitChanged && (
        <Alert color="yellow" title="You changed this habit in the meantime">
          Approving replaces its texts with the suggested ones, also the parts you changed. Compare them below, or edit
          the suggestion first.
        </Alert>
      )}
      <Stack gap="xs" component="section">
        <Title order={4}>Why</Title>
        <Text className={classes.prose}>{suggestion.reason}</Text>
        {suggestion.kind === "new" && (
          <Text size="sm" c="dimmed">
            {`Found in ${String(suggestion.runs_found)} checks`}
          </Text>
        )}
      </Stack>
      {pending && editing ? (
        <Stack gap="sm">
          <HabitFields draft={draft} onChange={setDraft} />
          <Button
            variant="default"
            style={{ alignSelf: "flex-start" }}
            disabled={busy !== null}
            onClick={() => {
              setDraft(toDraft(suggestion));
              setEditing(false);
            }}
          >
            Discard edits
          </Button>
        </Stack>
      ) : (
        <>
          {pending && (
            <Button
              variant="default"
              style={{ alignSelf: "flex-start" }}
              onClick={() => {
                setEditing(true);
              }}
            >
              Edit before approving
            </Button>
          )}
          <SuggestionTexts suggested={suggestion} current={pending && suggestion.kind === "definition" ? habit : null} />
        </>
      )}
      <details>
        <summary className={activityClasses.summary}>
          {`Show ${String(cases.length)} ${cases.length === 1 ? "case" : "cases"}`}
        </summary>
        <Stack gap="xs" component="ol" mt="sm" mb={0} mx={0} p={0}>
          {cases.map((habitCase) => (
            <Stack key={habitCase.id} component="li" gap="xs" className={activityClasses.entry}>
              <HabitCaseContent habitCase={habitCase} secondName={undefined} />
            </Stack>
          ))}
        </Stack>
      </details>
    </Stack>
  );
};
