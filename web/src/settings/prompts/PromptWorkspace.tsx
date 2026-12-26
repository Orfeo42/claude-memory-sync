import { Alert, Badge, Button, Stack, Tabs, Text, Textarea } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, getPromptHistory, resetPrompt, savePrompt } from "../../api";
import type { Prompt } from "../../types";
import { ConfirmButton } from "../../ui/ConfirmButton";
import { Diff } from "../../ui/Diff";
import { LeaveGuard } from "../../ui/LeaveGuard";
import { Markdown } from "../../ui/Markdown";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { textDiff } from "../../ui/textDiff";
import { useLoad } from "../../ui/useLoad";
import { useSessionDraft } from "../../ui/useSessionDraft";
import { keyInWords } from "../../ui/names";
import { PromptHistory } from "./PromptHistory";
import classes from "./PromptWorkspace.module.css";

export const PromptWorkspace = ({ initial }: { initial: Prompt }): JSX.Element => {
  const { name } = initial;
  const [prompt, setPrompt] = useState(initial);
  const [draft, setDraft] = useState(initial.content);
  const [tab, setTab] = useState<string | null>("read");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const history = useLoad((signal) => getPromptHistory(name, signal), [name]);
  const dirty = draft !== prompt.content;
  const difference = tab === "changes" ? textDiff(prompt.default, draft) : "";

  const apply = (stored: Prompt, message: string): void => {
    setPrompt(stored);
    setDraft(stored.content);
    setTab("read");
    notifications.show({ color: "green", message });
    if (history.status === "ready") {
      history.reload();
    }
  };

  const save = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      apply(await savePrompt(name, draft), "Prompt saved");
    } catch (saveError: unknown) {
      setError(errorMessage(saveError));
    }
    setBusy(false);
  };

  const reset = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      apply(await resetPrompt(name), "Prompt reset to default");
    } catch (resetError: unknown) {
      setError(errorMessage(resetError));
    }
    setBusy(false);
  };

  const restore = (content: string): void => {
    setDraft(content);
    setTab("edit");
  };

  useSessionDraft(`prompt:${name}`, dirty ? draft : undefined, (stored) => {
    if (typeof stored === "string") {
      restore(stored);
    }
  });

  return (
    <Stack gap="md">
      <LeaveGuard unsaved={dirty} />
      <PageHeader
        title={keyInWords(name)}
        description={prompt.description}
        actions={
          <>
            {dirty ? (
              <Text c="dimmed" role="status">
                Unsaved changes
              </Text>
            ) : null}
            {prompt.overridden ? <Badge variant="light">Changed</Badge> : null}
            {tab === "read" ? (
              <Button
                variant="default"
                onClick={() => {
                  setTab("edit");
                }}
              >
                Edit
              </Button>
            ) : null}
            <ConfirmButton
              label="Reset to default"
              title="Reset to default?"
              message="Your version of this prompt is removed and the default is used again. It stays in the history."
              danger
              disabled={busy || !prompt.overridden}
              onConfirm={() => {
                void reset();
              }}
            />
            <Button
              loading={busy}
              disabled={!dirty || draft === ""}
              onClick={() => {
                void save();
              }}
            >
              Save
            </Button>
          </>
        }
      />
      {prompt.warnings.length > 0 ? (
        <Alert color="yellow" icon={<IconAlertTriangle aria-hidden />} role="note">
          {`This override was written for the old knowledge base layout. It mentions: ${prompt.warnings.join(", ")}. Review it or reset to the default.`}
        </Alert>
      ) : null}
      {error !== null ? (
        <Text c="var(--mantine-color-error)" role="alert">
          {error}
        </Text>
      ) : null}
      <Tabs value={tab} onChange={setTab} keepMounted={false}>
        <Tabs.List mb="md">
          <Tabs.Tab value="read">Read</Tabs.Tab>
          <Tabs.Tab value="edit">Edit</Tabs.Tab>
          <Tabs.Tab value="changes">Changes from default</Tabs.Tab>
          <Tabs.Tab value="history">History</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="read">
          <div className={classes.read}>
            <Markdown content={draft} keepLineBreaks />
          </div>
        </Tabs.Panel>
        <Tabs.Panel value="edit">
          <Textarea
            aria-label="Prompt content"
            classNames={{ input: classes.editor }}
            spellCheck={false}
            value={draft}
            disabled={busy}
            onChange={(event) => {
              setDraft(event.target.value);
            }}
          />
        </Tabs.Panel>
        <Tabs.Panel value="changes">
          {difference === "" ? (
            <Text>Same as the default.</Text>
          ) : (
            <Diff text={difference} label="Changes from the default" />
          )}
        </Tabs.Panel>
        <Tabs.Panel value="history">
          {history.status === "ready" ? (
            <ReloadAlert error={history.reloadError} onRetry={history.reload} />
          ) : null}
          <PromptHistory history={history} dirty={dirty} onRestore={restore} />
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
};
