import { Alert, Anchor, Button, Code, Stack, Text, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconArrowLeft } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { dismissRepeat, errorMessage, getRepeat, restoreRepeat } from "../api";
import { formatTime } from "../format";
import { hrefFor } from "../route";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { projectLabel } from "../ui/names";
import { useLoad } from "../ui/useLoad";
import classes from "./ActivityPage.module.css";
import { REPEAT_KINDS } from "./labels";

const MAIN_LOG = "main";

type Props = {
  id: string;
  onChanged: () => void;
};

export const RepeatDetail = ({ id, onChanged }: Props): JSX.Element => {
  const state = useLoad((signal) => getRepeat(id, signal), [id]);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<{ title: string; message: string } | null>(null);

  const back = (
    <Button
      component="a"
      href={hrefFor({ section: "activity", view: "repeated", id: null })}
      variant="default"
      hiddenFrom="md"
      leftSection={<IconArrowLeft aria-hidden />}
      style={{ alignSelf: "flex-start" }}
    >
      Back
    </Button>
  );

  if (state.status !== "ready") {
    return (
      <Stack>
        {back}
        {state.status === "error" ? (
          <ErrorState message={state.message} onRetry={state.retry} />
        ) : (
          <Loading />
        )}
      </Stack>
    );
  }

  const candidate = state.data;

  const change = async (): Promise<void> => {
    setSaving(true);
    setSaveError(null);
    try {
      await (candidate.dismissed ? restoreRepeat(id) : dismissRepeat(id));
      notifications.show({ color: "green", message: candidate.dismissed ? "Restored" : "Dismissed" });
      onChanged();
    } catch (error: unknown) {
      setSaveError({
        title: candidate.dismissed ? "This could not be restored" : "This could not be dismissed",
        message: errorMessage(error),
      });
    }
    setSaving(false);
  };

  return (
    <Stack gap="lg">
      {back}
      <Stack gap="sm">
        <Title order={3}>{REPEAT_KINDS[candidate.kind]}</Title>
        <Code block fz="sm">
          <span className={classes.output}>{candidate.example}</span>
        </Code>
        <Text fw={600}>Counted as</Text>
        <Code block fz="sm">
          <span className={classes.output}>{candidate.pattern}</span>
        </Code>
        <Text c="dimmed">First seen {formatTime(candidate.first_at)}</Text>
        <Text c="dimmed">Last seen {formatTime(candidate.last_at)}</Text>
        <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
          Projects: {candidate.projects.map(projectLabel).join(", ")}
        </Text>
        <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
          Machines: {candidate.machines.join(", ")}
        </Text>
      </Stack>
      <Button
        variant="default"
        loading={saving}
        style={{ alignSelf: "flex-start" }}
        onClick={() => {
          void change();
        }}
      >
        {candidate.dismissed ? "Restore" : "Dismiss"}
      </Button>
      {saveError !== null && (
        <Alert color="red" title={saveError.title}>
          {saveError.message}
        </Alert>
      )}
      <Stack gap="sm" component="section">
        <Title order={4}>Places</Title>
        <Text c="dimmed">The newest place of each session, at most 20.</Text>
        <Stack gap="xs" component="ol" m={0} p={0}>
          {candidate.places.map((place) => (
            <Stack
              key={`${place.session_id}/${place.log}/${String(place.entry)}`}
              gap={4}
              component="li"
              className={classes.entry}
            >
              <Text fw={600}>{formatTime(place.time)}</Text>
              <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
                {[
                  projectLabel(place.project),
                  place.machine,
                  ...(place.log === MAIN_LOG ? [] : [`Subagent: ${place.log}`]),
                ].join(" · ")}
              </Text>
              <Text className={classes.output}>{place.text}</Text>
              {place.command !== "" && (
                <details>
                  <summary className={classes.summary}>
                    {candidate.kind === "error" ? "Command" : "First command"}
                  </summary>
                  <Code block fz="sm" mt="xs">
                    <span className={classes.output}>{place.command}</span>
                  </Code>
                </details>
              )}
              <Anchor
                href={hrefFor({
                  section: "activity",
                  view: "sessions",
                  id: place.session_id,
                  place: { log: place.log, entry: place.entry },
                })}
                style={{ alignSelf: "flex-start" }}
              >
                Open in session
              </Anchor>
            </Stack>
          ))}
        </Stack>
      </Stack>
    </Stack>
  );
};
