import { Button, Group, Loader, NativeSelect, Paper, Stack, Text, Textarea, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { useEffect, useEffectEvent, useState } from "react";
import type { Dispatch, JSX, SetStateAction } from "react";
import { applyRevision, chatProposal, errorMessage } from "../api";
import { MODELS } from "../types";
import type { ChatMessage, Model } from "../types";
import { LeaveGuard } from "../ui/LeaveGuard";
import { Markdown } from "../ui/Markdown";
import { useSessionDraft } from "../ui/useSessionDraft";
import classes from "./Inbox.module.css";

const FILE_MARKER = "===FILE:";

export type Chat = {
  messages: readonly ChatMessage[];
  busy: boolean;
  returned?: string;
};

export type Chats = Readonly<Partial<Record<string, Chat>>>;

type Props = {
  proposalId: string;
  chat: Chat | undefined;
  setChats: Dispatch<SetStateAction<Chats>>;
  model: Model;
  onModelChange: (model: Model) => void;
  onRevised: () => void;
};

export const Discussion = ({
  proposalId,
  chat,
  setChats,
  model,
  onModelChange,
  onRevised,
}: Props): JSX.Element => {
  const [draft, setDraft] = useState(() => chat?.returned ?? "");
  const messages = chat?.messages ?? [];
  const busy = chat?.busy ?? false;
  const lastReply = [...messages].reverse().find((message) => message.role === "assistant");

  useSessionDraft(`message:${proposalId}`, draft.trim() !== "" ? draft : undefined, (stored) => {
    if (typeof stored === "string") {
      setDraft((current) => [current, stored].filter(Boolean).join("\n"));
    }
  });

  const forgetReturned = useEffectEvent(() => {
    if (chat?.returned === undefined) {
      return;
    }
    setChats((current) => {
      const others = Object.fromEntries(Object.entries(current).filter(([id]) => id !== proposalId));
      return chat.messages.length === 0
        ? others
        : { ...others, [proposalId]: { messages: chat.messages, busy: chat.busy } };
    });
  });

  useEffect(() => {
    forgetReturned();
  }, []);

  const send = async (): Promise<void> => {
    const content = draft.trim();
    if (content === "" || busy) {
      return;
    }
    setDraft("");
    const asked: readonly ChatMessage[] = [
      ...messages,
      { id: messages.length + 1, role: "user", content },
    ];
    setChats((current) => ({ ...current, [proposalId]: { messages: asked, busy: true } }));
    try {
      const reply = await chatProposal(
        proposalId,
        content,
        model,
        messages.map(({ role, content: text }) => ({ role, content: text })),
      );
      setChats((current) => ({
        ...current,
        [proposalId]: {
          messages: [...asked, { id: asked.length + 1, role: "assistant", content: reply }],
          busy: false,
        },
      }));
    } catch (error: unknown) {
      setChats((current) => ({ ...current, [proposalId]: { messages: asked, busy: false } }));
      notifications.show({ color: "red", title: "Chat failed", message: errorMessage(error) });
    }
  };

  const apply = async (reply: string): Promise<void> => {
    setChats((current) => ({ ...current, [proposalId]: { messages, busy: true } }));
    try {
      const result = await applyRevision(proposalId, reply);
      notifications.show({
        color: "green",
        message: `Revision applied to ${String(result.applied.length)} file(s)`,
      });
      onRevised();
    } catch (error: unknown) {
      notifications.show({
        color: "red",
        title: "Revision failed",
        message: errorMessage(error),
      });
    }
    setChats((current) => ({ ...current, [proposalId]: { messages, busy: false } }));
  };

  return (
    <Stack gap="sm" component="section">
      <LeaveGuard unsaved={draft.trim() !== ""} />
      <Title order={4}>Discuss</Title>
      {messages.length === 0 && (
        <Text c="dimmed">
          Ask the model for changes, then apply its revision to the files before you approve.
        </Text>
      )}
      {messages.map((message) => (
        <Paper
          key={message.id}
          withBorder
          p="sm"
          className={classes.message}
          data-role={message.role}
        >
          <Text size="sm" fw={600}>
            {message.role === "user" ? "You" : "Model"}
          </Text>
          <Markdown content={message.content} />
        </Paper>
      ))}
      {busy && (
        <Group gap="sm" role="status">
          <Loader size="sm" />
          <Text>Working…</Text>
        </Group>
      )}
      <Textarea
        aria-label="Message"
        placeholder="Ask for changes or clarifications…"
        autosize
        minRows={2}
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
        <NativeSelect
          aria-label="Model"
          data={[...MODELS]}
          value={model}
          disabled={busy}
          onChange={(event) => {
            const next = MODELS.find((option) => option === event.currentTarget.value);
            if (next !== undefined) {
              onModelChange(next);
            }
          }}
        />
        <Button
          variant="default"
          size="md"
          disabled={busy || draft.trim() === ""}
          onClick={() => {
            void send();
          }}
        >
          Send
        </Button>
        {lastReply?.content.includes(FILE_MARKER) === true && (
          <Button
            variant="light"
            size="md"
            disabled={busy}
            onClick={() => {
              void apply(lastReply.content);
            }}
          >
            Apply revision
          </Button>
        )}
      </Group>
    </Stack>
  );
};
