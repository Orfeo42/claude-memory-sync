import { Button, Group, NativeSelect, Stack, Text, TextInput } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, setSchedule } from "../../api";
import type { Flow } from "../../types";
import { LeaveGuard } from "../../ui/LeaveGuard";
import { flowName } from "../../ui/names";
import { useSessionDraft } from "../../ui/useSessionDraft";
import { describeCron } from "./cron";

const CUSTOM = "";

const CHOICES = [
  "*/10 * * * *",
  "*/30 * * * *",
  "0 * * * *",
  "0 */6 * * *",
  "0 1 * * *",
  "0 1 * * 0",
  "0 1 1 * *",
];

const OPTIONS = [
  { value: CUSTOM, label: "Custom" },
  ...CHOICES.map((value) => ({ value, label: describeCron(value) })),
];

type Props = {
  flow: Flow;
  onClose: () => void;
  onSaved: () => void;
};

export const ScheduleEditor = ({ flow, onClose, onSaved }: Props): JSX.Element => {
  const [draft, setDraft] = useState(flow.schedule);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useSessionDraft(`schedule:${flow.name}`, draft !== flow.schedule ? draft : undefined, (stored) => {
    if (typeof stored === "string") {
      setDraft(stored);
    }
  });

  const save = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      await setSchedule(flow.name, draft.trim());
      notifications.show({ color: "green", message: `${flowName(flow.name)} schedule saved` });
      onSaved();
    } catch (saveError: unknown) {
      setError(errorMessage(saveError));
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <Stack gap="sm">
        <LeaveGuard unsaved={draft !== flow.schedule} />
        <NativeSelect
          label="Common choices"
          data={OPTIONS}
          value={CHOICES.includes(draft) ? draft : CUSTOM}
          disabled={busy}
          onChange={(event) => {
            if (event.target.value !== CUSTOM) {
              setDraft(event.target.value);
            }
          }}
        />
        <TextInput
          label="Cron expression"
          description="Minute, hour, day, month, weekday"
          spellCheck={false}
          autoComplete="off"
          styles={{ input: { fontFamily: "var(--mantine-font-family-monospace)" } }}
          value={draft}
          error={error !== null}
          disabled={busy}
          onChange={(event) => {
            setDraft(event.target.value);
          }}
        />
        {error !== null ? (
          <Text c="var(--mantine-color-error)" role="alert">
            {error}
          </Text>
        ) : null}
        {describeCron(draft) === draft ? null : <Text c="dimmed">{describeCron(draft)}</Text>}
        <Group gap="sm">
          <Button type="submit" loading={busy} disabled={draft.trim() === ""}>
            Save schedule
          </Button>
          <Button variant="default" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
        </Group>
      </Stack>
    </form>
  );
};
