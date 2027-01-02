import { Alert, Button, Group, Stack, Textarea, TextInput } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, saveHabit } from "../api";
import type { Habit } from "../types";
import { LeaveGuard } from "../ui/LeaveGuard";
import { useSessionDraft } from "../ui/useSessionDraft";

const INSTEAD_MAX_LENGTH = 2000;

type Draft = {
  name: string;
  definition: string;
  instead: string;
  signs: string;
  notThis: string;
};

type Props = {
  habit: Habit;
  onSaved: () => void;
  onCancel: () => void;
};

const toDraft = (habit: Habit): Draft => ({
  name: habit.name,
  definition: habit.definition,
  instead: habit.instead,
  signs: habit.signs.join("\n"),
  notThis: habit.not_this.join("\n"),
});

const toLines = (text: string): string[] =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");

export const HabitForm = ({ habit, onSaved, onCancel }: Props): JSX.Element => {
  const [draft, setDraft] = useState(() => toDraft(habit));
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const unsaved = JSON.stringify(draft) !== JSON.stringify(toDraft(habit));

  useSessionDraft(`habit:${habit.id}`, unsaved ? draft : undefined, (stored) => {
    if (
      typeof stored === "object" &&
      stored !== null &&
      "name" in stored &&
      typeof stored.name === "string" &&
      "definition" in stored &&
      typeof stored.definition === "string" &&
      "signs" in stored &&
      typeof stored.signs === "string" &&
      "notThis" in stored &&
      typeof stored.notThis === "string"
    ) {
      setDraft({
        name: stored.name,
        definition: stored.definition,
        instead: "instead" in stored && typeof stored.instead === "string" ? stored.instead : habit.instead,
        signs: stored.signs,
        notThis: stored.notThis,
      });
    }
  });

  const save = async (): Promise<void> => {
    setSaving(true);
    setSaveError(null);
    try {
      await saveHabit(habit.id, {
        name: draft.name,
        definition: draft.definition,
        instead: draft.instead,
        signs: toLines(draft.signs),
        not_this: toLines(draft.notThis),
      });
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
      <TextInput
        label="Name"
        value={draft.name}
        onChange={(event) => {
          setDraft({ ...draft, name: event.currentTarget.value });
        }}
      />
      <Textarea
        label="Definition"
        autosize
        minRows={3}
        value={draft.definition}
        onChange={(event) => {
          setDraft({ ...draft, definition: event.currentTarget.value });
        }}
      />
      <Textarea
        label="What to do instead"
        autosize
        minRows={3}
        maxLength={INSTEAD_MAX_LENGTH}
        value={draft.instead}
        onChange={(event) => {
          setDraft({ ...draft, instead: event.currentTarget.value });
        }}
      />
      <Textarea
        label="Signs"
        description="One per line."
        autosize
        minRows={3}
        value={draft.signs}
        onChange={(event) => {
          setDraft({ ...draft, signs: event.currentTarget.value });
        }}
      />
      <Textarea
        label="Not this"
        description="One per line."
        autosize
        minRows={3}
        value={draft.notThis}
        onChange={(event) => {
          setDraft({ ...draft, notThis: event.currentTarget.value });
        }}
      />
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
