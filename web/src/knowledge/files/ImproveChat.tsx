import { Button, Group, NativeSelect, Paper, Stack, Text, Textarea } from "@mantine/core";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { chatLibraryFile, reviseLibraryFile, saveLibraryFile } from "../../api";
import { returnUnanswered } from "../../session";
import { isChatMessage, isLibraryRevision, MODELS } from "../../types";
import type { ChatMessage, LibraryRevision, Model } from "../../types";
import { Diff } from "../../ui/Diff";
import { LeaveGuard } from "../../ui/LeaveGuard";
import { Markdown } from "../../ui/Markdown";
import { useSessionDraft } from "../../ui/useSessionDraft";
import classes from "./files.module.css";
import { notifySaved } from "./notifySaved";
import { toProblem } from "./problem";
import type { Problem } from "./problem";
import { SaveProblem } from "./SaveProblem";

const MESSAGE_LENGTH = 20_000;

const MODEL_LABELS: Record<Model, string> = { sonnet: "Sonnet", opus: "Opus", haiku: "Haiku" };

type Props = {
  path: string;
  onSaved: () => void;
  onReload: () => void;
};

export const ImproveChat = ({ path, onSaved, onReload }: Props): JSX.Element => {
  const [chat, setChat] = useState<readonly ChatMessage[]>([]);
  const [model, setModel] = useState<Model>("sonnet");
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState<LibraryRevision | null>(null);
  const [problem, setProblem] = useState<Problem | null>(null);
  const nextId = useRef(1);
  const turns = chat.map(({ role, content }) => ({ role, content }));

  useSessionDraft(
    `chat:${path}`,
    chat.length > 0 || draft.trim() !== "" ? { chat, model, draft, revision } : undefined,
    (stored) => {
      if (
        typeof stored !== "object" ||
        stored === null ||
        !("chat" in stored && "model" in stored && "draft" in stored && "revision" in stored)
      ) {
        return;
      }
      const chosen = MODELS.find((value) => value === stored.model);
      if (
        chosen !== undefined &&
        typeof stored.draft === "string" &&
        Array.isArray(stored.chat) &&
        stored.chat.every(isChatMessage) &&
        (stored.revision === null || isLibraryRevision(stored.revision))
      ) {
        const restored = returnUnanswered(stored.chat, stored.draft);
        nextId.current = Math.max(0, ...restored.messages.map((message) => message.id)) + 1;
        setChat(restored.messages);
        setModel(chosen);
        setDraft(restored.draft);
        setRevision(stored.revision);
      }
    },
  );

  const send = async (): Promise<void> => {
    const message = draft.trim();
    if (message === "" || busy) {
      return;
    }
    const userId = nextId.current++;
    setDraft("");
    setChat([...chat, { id: userId, role: "user", content: message }]);
    setBusy(true);
    setProblem(null);
    try {
      const reply = await chatLibraryFile(path, message, model, turns);
      const replyId = nextId.current++;
      setChat((current) => [...current, { id: replyId, role: "assistant", content: reply }]);
    } catch (error: unknown) {
      setProblem(toProblem(error));
    }
    setBusy(false);
  };

  const revise = async (): Promise<void> => {
    setBusy(true);
    setProblem(null);
    try {
      setRevision(await reviseLibraryFile(path, model, turns));
    } catch (error: unknown) {
      setProblem(toProblem(error));
    }
    setBusy(false);
  };

  const save = async (next: LibraryRevision): Promise<void> => {
    setBusy(true);
    setProblem(null);
    try {
      await saveLibraryFile(path, next.content, next.base_sha256);
      setRevision(null);
      notifySaved();
      onSaved();
    } catch (error: unknown) {
      setProblem(toProblem(error));
    }
    setBusy(false);
  };

  return (
    <Stack gap="md" maw="75ch">
      <LeaveGuard unsaved={chat.length > 0 || draft.trim() !== ""} />
      {chat.length === 0 ? (
        <Text c="dimmed">Describe what to change in this file, then draft a revision.</Text>
      ) : null}
      {chat.map((message) => (
        <Paper key={message.id} withBorder p="sm" className={classes.message}>
          <Text fw={600}>{message.role === "user" ? "You" : "Claude"}</Text>
          <Markdown content={message.content} />
        </Paper>
      ))}
      {busy ? (
        <Text c="dimmed" role="status">
          Working…
        </Text>
      ) : null}
      <Textarea
        label="Message"
        placeholder="Ask for changes"
        autosize
        minRows={2}
        maxLength={MESSAGE_LENGTH}
        value={draft}
        disabled={busy}
        onChange={(event) => {
          setDraft(event.currentTarget.value);
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.shiftKey) {
            event.preventDefault();
            void send();
          }
        }}
      />
      <Group gap="sm">
        <Button
          variant="default"
          disabled={busy || draft.trim() === ""}
          onClick={() => {
            void send();
          }}
        >
          Send
        </Button>
        <Button
          disabled={busy || chat.length === 0}
          onClick={() => {
            void revise();
          }}
        >
          Draft revision
        </Button>
        <NativeSelect
          aria-label="Model"
          data={MODELS.map((value) => ({ value, label: MODEL_LABELS[value] }))}
          value={model}
          disabled={busy}
          onChange={(event) => {
            const chosen = MODELS.find((value) => value === event.currentTarget.value);
            if (chosen !== undefined) {
              setModel(chosen);
            }
          }}
        />
      </Group>
      {revision === null ? null : (
        <Stack gap="sm">
          <Diff text={revision.diff} label="Proposed revision" />
          <Group gap="sm">
            <Button
              disabled={busy}
              onClick={() => {
                void save(revision);
              }}
            >
              Save this version
            </Button>
            <Button
              variant="default"
              disabled={busy}
              onClick={() => {
                setRevision(null);
              }}
            >
              Discard
            </Button>
          </Group>
        </Stack>
      )}
      {problem === null ? null : (
        <SaveProblem
          problem={problem}
          reloadLabel="Reload file"
          onReload={() => {
            setRevision(null);
            setProblem(null);
            onReload();
          }}
        />
      )}
    </Stack>
  );
};
