import { Alert, Button, Code, Group, NativeSelect, Stack, Text, Title } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { deleteExtract, errorMessage, getExtract } from "../api";
import { formatBytes, formatTime } from "../format";
import { hrefFor } from "../route";
import type { SessionPlace } from "../route";
import { ConfirmButton } from "../ui/ConfirmButton";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { projectLabel } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import { useLoad } from "../ui/useLoad";
import { EntryList } from "./EntryList";
import { entryCount } from "./labels";

const MAIN_LOG = "main";

type Props = {
  id: string;
  place?: SessionPlace | undefined;
  onDeleted: () => void;
};

export const SessionDetail = ({ id, place, onDeleted }: Props): JSX.Element => {
  const state = useLoad((signal) => getExtract(id, signal), [id]);
  const [selectedLog, setSelectedLog] = useState(MAIN_LOG);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const back = (
    <Button
      component="a"
      href={hrefFor({ section: "activity", view: "sessions", id: null })}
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

  const session = state.data;
  const wantedLog = place?.log ?? selectedLog;
  const log = session.logs.find((item) => item.log === wantedLog) ?? session.logs[0];
  const mark = place !== undefined && log?.log === place.log ? place.entry : null;

  const showLog = (name: string): void => {
    setSelectedLog(name);
    if (place !== undefined) {
      window.location.hash = hrefFor({ section: "activity", view: "sessions", id });
    }
  };

  const remove = async (): Promise<void> => {
    setDeleting(true);
    setDeleteError(null);
    try {
      await deleteExtract(id);
      onDeleted();
    } catch (error: unknown) {
      setDeleteError(errorMessage(error));
    }
    setDeleting(false);
  };

  return (
    <Stack gap="lg">
      {back}
      <Stack gap={4}>
        <Title order={3} style={{ overflowWrap: "anywhere" }}>
          {session.title === "" ? "Untitled session" : session.title}
        </Title>
        <Text c="dimmed">
          {projectLabel(session.project)} · {session.machine}
        </Text>
        {session.tool !== "" && <Text c="dimmed">{session.tool}</Text>}
        <Text c="dimmed">
          Session <Code fz="sm" style={{ overflowWrap: "anywhere" }}>{session.session}</Code>
        </Text>
        <Text c="dimmed">
          First activity {formatTime(session.first_at)}
        </Text>
        <Text c="dimmed">
          Last activity {formatTime(session.last_at)} (<RelativeTime value={session.last_at} />)
        </Text>
        <Text c="dimmed">
          {entryCount(session.entries)} · {formatBytes(session.bytes)}
        </Text>
      </Stack>
      <Group>
        <ConfirmButton
          label="Delete session"
          title="Delete this session?"
          message="It cannot be undone, and this session does not come back when it is resumed. Its corrections under Habits are deleted too."
          danger
          loading={deleting}
          onConfirm={() => {
            void remove();
          }}
        />
      </Group>
      {deleteError !== null && (
        <Alert color="red" title="This session could not be deleted">
          {deleteError}
        </Alert>
      )}
      {session.logs.length > 1 && log !== undefined && (
        <NativeSelect
          label="Log"
          value={log.log}
          data={session.logs.map((item) => ({
            value: item.log,
            label:
              item.log === MAIN_LOG
                ? "Main session"
                : `Subagent: ${item.title === "" ? item.log : item.title}`,
          }))}
          onChange={(event) => {
            showLog(event.currentTarget.value);
          }}
        />
      )}
      <Stack gap="sm" component="section">
        <Title order={4}>Entries</Title>
        {log !== undefined && log.dropped > 0 && (
          <Text>
            {log.dropped === 1
              ? "1 entry was left out because it held or could hold a secret."
              : `${String(log.dropped)} entries were left out because they held or could hold a secret.`}
          </Text>
        )}
        {log === undefined ? (
          <Text c="dimmed">No entries.</Text>
        ) : (
          <>
            {place !== undefined && (
              <Button
                variant="default"
                style={{ alignSelf: "flex-start" }}
                onClick={() => {
                  showLog(log.log);
                }}
              >
                Show from the beginning
              </Button>
            )}
            <EntryList key={`${log.log}:${String(mark)}`} id={id} log={log.log} mark={mark} />
          </>
        )}
      </Stack>
    </Stack>
  );
};
