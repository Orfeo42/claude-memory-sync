import { Alert, Anchor, Button, Group, NativeSelect, Stack, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { decideHabitCase, errorMessage } from "../api";
import { hrefFor } from "../route";
import type { HabitCase, HabitDecision } from "../types";
import { LongText } from "../ui/LongText";
import { projectLabel } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import classes from "./ActivityPage.module.css";
import { NO_HABIT } from "./labels";

type Props = {
  habitCase: HabitCase;
  targets: readonly { value: string; label: string }[];
  secondName: string | undefined;
  onDecided: () => void;
};

export const HabitCaseItem = ({ habitCase, targets, secondName, onDecided }: Props): JSX.Element => {
  const rejected = habitCase.verdict === "not_correction";
  const [choosing, setChoosing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  const decide = async (decision: HabitDecision): Promise<void> => {
    setSaving(true);
    setSaveError(null);
    try {
      await decideHabitCase(habitCase.id, decision);
      notifications.show({ color: "green", message: "Saved" });
      onDecided();
    } catch (error: unknown) {
      setSaveError(errorMessage(error));
    }
    setSaving(false);
  };

  return (
    <Stack component="li" gap="xs" className={classes.entry}>
      <Text c="dimmed" style={{ overflowWrap: "anywhere" }}>
        {projectLabel(habitCase.project)}
        {" · "}
        <RelativeTime value={habitCase.at} />
      </Text>
      {habitCase.decided_at !== null && <Text fw={600}>Checked by you</Text>}
      <LongText content={habitCase.user} />
      {secondName !== undefined && (
        <Text size="sm" c="dimmed">
          Could also be: {secondName}
        </Text>
      )}
      {(habitCase.asked !== "" || habitCase.did !== "" || habitCase.said !== "") && (
        <details>
          <summary className={classes.summary}>What came before</summary>
          <Stack gap="xs" mt="xs">
            {habitCase.asked !== "" && (
              <>
                <Text fw={600}>Asked</Text>
                <LongText content={habitCase.asked} />
              </>
            )}
            {habitCase.did !== "" && (
              <>
                <Text fw={600}>Did</Text>
                <LongText content={habitCase.did} plain />
              </>
            )}
            {habitCase.said !== "" && (
              <>
                <Text fw={600}>Said</Text>
                <LongText content={habitCase.said} />
              </>
            )}
          </Stack>
        </details>
      )}
      {habitCase.afterward !== "" && (
        <details>
          <summary className={classes.summary}>What came after</summary>
          <LongText content={habitCase.afterward} />
        </details>
      )}
      <Anchor
        href={hrefFor({ section: "activity", view: "sessions", id: habitCase.session_id })}
        style={{ alignSelf: "flex-start" }}
      >
        Open in session
      </Anchor>
      <Group gap="sm" align="flex-end">
        {(!rejected || choosing) && (
          <NativeSelect
            label="Move to"
            value=""
            disabled={saving}
            data={[{ value: "", label: "Choose a habit" }, ...targets]}
            onChange={(event) => {
              const value = event.currentTarget.value;
              if (value !== "") {
                void decide({ habit_id: value === NO_HABIT ? null : value, verdict: "counted" });
              }
            }}
          />
        )}
        <Button
          variant="default"
          loading={saving}
          onClick={() => {
            if (rejected) {
              setChoosing(true);
              return;
            }
            void decide({ habit_id: null, verdict: "not_correction" });
          }}
        >
          {rejected ? "It was a correction" : "Not a correction"}
        </Button>
      </Group>
      {saveError !== null && (
        <Alert color="red" title="The case could not be changed">
          {saveError}
        </Alert>
      )}
    </Stack>
  );
};
