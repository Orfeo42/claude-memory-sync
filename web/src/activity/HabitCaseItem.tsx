import { Alert, Button, Group, NativeSelect, Stack } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { decideHabitCase, deleteHabitCase, errorMessage } from "../api";
import type { HabitCase, HabitDecision } from "../types";
import { ConfirmButton } from "../ui/ConfirmButton";
import classes from "./ActivityPage.module.css";
import { HabitCaseContent } from "./HabitCaseContent";
import { NO_HABIT } from "./labels";

type Props = {
  habitCase: HabitCase;
  targets: readonly { value: string; label: string }[];
  secondName: string | undefined;
  onChanged: () => void;
};

export const HabitCaseItem = ({ habitCase, targets, secondName, onChanged }: Props): JSX.Element => {
  const rejected = habitCase.verdict === "not_correction";
  const [choosing, setChoosing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<{ title: string; message: string } | null>(null);

  const change = async (action: HabitDecision | "delete"): Promise<void> => {
    setSaving(true);
    setFailure(null);
    try {
      if (action === "delete") {
        await deleteHabitCase(habitCase.id);
      } else {
        await decideHabitCase(habitCase.id, action);
      }
      notifications.show({ color: "green", message: action === "delete" ? "Deleted" : "Saved" });
      onChanged();
    } catch (error: unknown) {
      setFailure({
        title: action === "delete" ? "The case could not be deleted" : "The case could not be changed",
        message: errorMessage(error),
      });
    }
    setSaving(false);
  };

  return (
    <Stack component="li" gap="xs" className={classes.entry}>
      <HabitCaseContent habitCase={habitCase} secondName={secondName} />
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
                void change({ habit_id: value === NO_HABIT ? null : value, verdict: "counted" });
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
            void change({ habit_id: null, verdict: "not_correction" });
          }}
        >
          {rejected ? "It was a correction" : "Not a correction"}
        </Button>
        <ConfirmButton
          label="Delete"
          title="Delete this case?"
          message="Its text is removed for good and it no longer counts. The session itself stays, if it still exists."
          danger
          loading={saving}
          onConfirm={() => {
            void change("delete");
          }}
        />
      </Group>
      {failure !== null && (
        <Alert color="red" title={failure.title}>
          {failure.message}
        </Alert>
      )}
    </Stack>
  );
};
