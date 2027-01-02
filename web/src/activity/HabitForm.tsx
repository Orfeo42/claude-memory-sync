import { Alert, Button, Group, Stack } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, saveHabit } from "../api";
import type { Habit } from "../types";
import { LeaveGuard } from "../ui/LeaveGuard";
import { useSessionDraft } from "../ui/useSessionDraft";
import { restoreDraft, toDraft, toText } from "./habitDraft";
import { HabitFields } from "./HabitFields";

type Props = {
  habit: Habit;
  onSaved: () => void;
  onCancel: () => void;
};

export const HabitForm = ({ habit, onSaved, onCancel }: Props): JSX.Element => {
  const [draft, setDraft] = useState(() => toDraft(habit));
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const unsaved = JSON.stringify(draft) !== JSON.stringify(toDraft(habit));

  useSessionDraft(`habit:${habit.id}`, unsaved ? draft : undefined, (stored) => {
    const restored = restoreDraft(stored, habit.instead);
    if (restored !== null) {
      setDraft(restored);
    }
  });

  const save = async (): Promise<void> => {
    setSaving(true);
    setSaveError(null);
    try {
      await saveHabit(habit.id, toText(draft));
      notifications.show({ color: "green", message: "Saved" });
      onSaved();
    } catch (error: unknown) {
      setSaveError(errorMessage(error));
      setSaving(false);
    }
  };

  return (
    <Stack
      component="form"
      gap="sm"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <LeaveGuard unsaved={unsaved} />
      <HabitFields draft={draft} onChange={setDraft} />
      {saveError !== null && (
        <Alert color="red" title="The habit could not be saved">
          {saveError}
        </Alert>
      )}
      <Group gap="sm">
        <Button type="submit" loading={saving}>
          Save
        </Button>
        <Button variant="default" disabled={saving} onClick={onCancel}>
          Cancel
        </Button>
      </Group>
    </Stack>
  );
};
