import { Button, Group, Stack, Text, TextInput, Textarea } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { saveLibraryFile } from "../../api";
import type { LibraryContent } from "../../types";
import { Diff } from "../../ui/Diff";
import { textDiff } from "../../ui/textDiff";
import { useSessionDraft } from "../../ui/useSessionDraft";
import classes from "./files.module.css";
import { notifySaved } from "./notifySaved";
import { toProblem } from "./problem";
import type { Problem } from "./problem";
import { SaveProblem } from "./SaveProblem";

const MIN_ROWS = 16;
const MAX_ROWS = 32;
const REASON_LENGTH = 200;

type Props = {
  base: LibraryContent;
  text: string;
  onTextChange: (text: string) => void;
  onCancel: () => void;
  onClose: () => void;
  onSaved: () => void;
  onReload: () => void;
};

export const FileEditor = ({
  base,
  text,
  onTextChange,
  onCancel,
  onClose,
  onSaved,
  onReload,
}: Props): JSX.Element => {
  const [reason, setReason] = useState("");
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<Problem | null>(null);
  const unchanged = text === base.content;

  useSessionDraft(`reason:${base.path}`, unchanged || reason === "" ? undefined : reason, (stored) => {
    if (typeof stored === "string") {
      setReason(stored);
    }
  });

  const save = async (): Promise<void> => {
    setBusy(true);
    setProblem(null);
    try {
      const trimmed = reason.trim();
      await saveLibraryFile(base.path, text, base.sha256, trimmed === "" ? undefined : trimmed);
      notifySaved();
      onSaved();
      onClose();
    } catch (error: unknown) {
      setProblem(toProblem(error));
      setBusy(false);
    }
  };

  return (
    <Stack gap="md">
      {preview ? (
        <Stack gap="xs">
          <Text fw={600}>Your changes</Text>
          <Diff text={textDiff(base.content, text)} label="Your changes" />
        </Stack>
      ) : (
        <Textarea
          className={classes.editor}
          label="Content"
          autosize
          minRows={MIN_ROWS}
          maxRows={MAX_ROWS}
          spellCheck={false}
          value={text}
          onChange={(event) => {
            onTextChange(event.currentTarget.value);
          }}
        />
      )}
      <TextInput
        label="Reason (optional)"
        maxLength={REASON_LENGTH}
        value={reason}
        onChange={(event) => {
          setReason(event.currentTarget.value);
        }}
      />
      {problem === null ? null : (
        <SaveProblem
          problem={problem}
          reloadLabel="Discard my edit and reload"
          onReload={() => {
            onReload();
            onClose();
          }}
        />
      )}
      <Group gap="sm">
        {preview ? (
          <Button
            loading={busy}
            onClick={() => {
              void save();
            }}
          >
            Save
          </Button>
        ) : (
          <Button
            disabled={unchanged}
            onClick={() => {
              setPreview(true);
            }}
          >
            Preview changes
          </Button>
        )}
        {preview ? (
          <Button
            variant="default"
            disabled={busy}
            onClick={() => {
              setPreview(false);
              setProblem(null);
            }}
          >
            Back to editing
          </Button>
        ) : null}
        <Button variant="subtle" disabled={busy} onClick={onCancel}>
          Cancel
        </Button>
      </Group>
    </Stack>
  );
};
