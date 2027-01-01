import { Alert, Button, Group, Loader, NativeSelect, Paper, Stack, Title } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconMessages } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { deleteExtractProject, errorMessage, listExtracts } from "../api";
import { formatBytes } from "../format";
import { counted } from "../knowledge/files/labels";
import { ConfirmButton } from "../ui/ConfirmButton";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { projectLabel } from "../ui/names";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import { SessionRow } from "./SessionRow";
import { groupByDay } from "./time";

const PAGE_SIZE = 50;
const REFRESH_MS = 30_000;

export type SessionFilters = {
  project: string;
  machine: string;
  pages: number;
};

type Props = {
  filters: SessionFilters;
  selected: string | null;
  revision: number;
  onFilters: (filters: SessionFilters) => void;
  onOpen: () => void;
  onProjectDeleted: () => void;
};

export const SessionList = ({
  filters,
  selected,
  revision,
  onFilters,
  onOpen,
  onProjectDeleted,
}: Props): JSX.Element => {
  const { project, machine, pages } = filters;
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const state = useLoad(
    async (signal) => {
      const query = {
        limit: PAGE_SIZE,
        ...(project === "" ? {} : { project }),
        ...(machine === "" ? {} : { machine }),
      };
      let listing = await listExtracts({ ...query, offset: 0 }, signal);
      const sessions = [...listing.sessions];
      for (let page = 1; page < pages && sessions.length < listing.total; page += 1) {
        listing = await listExtracts({ ...query, offset: sessions.length }, signal);
        sessions.push(...listing.sessions);
      }
      return { ...listing, sessions };
    },
    [project, machine, revision],
  );

  useAutoReload(
    state.status === "error" ? state.retry : state.status === "ready" && !state.reloading ? state.reload : null,
    REFRESH_MS,
  );

  const projects = state.status === "ready" ? state.data.projects : [];
  const machines = state.status === "ready" ? state.data.machines : [];
  const chosen = projects.find((item) => item.project === project);

  const deleteProject = async (name: string): Promise<void> => {
    setDeleting(true);
    setDeleteError(null);
    try {
      const deleted = await deleteExtractProject(name);
      onFilters({ ...filters, project: "", pages: 1 });
      onProjectDeleted();
      notifications.show({
        color: "green",
        message: `${counted(deleted, "session")} of ${projectLabel(name)} deleted`,
      });
    } catch (error: unknown) {
      setDeleteError(errorMessage(error));
    }
    setDeleting(false);
  };

  return (
    <Stack gap="md">
      <Group gap="md" align="flex-end">
        <NativeSelect
          label="Project"
          value={project}
          data={[
            { value: "", label: "All projects" },
            ...projects.map((item) => ({ value: item.project, label: projectLabel(item.project) })),
          ]}
          onChange={(event) => {
            setDeleteError(null);
            onFilters({ ...filters, project: event.currentTarget.value, pages: 1 });
          }}
        />
        <NativeSelect
          label="Machine"
          value={machine}
          data={[
            { value: "", label: "All machines" },
            ...machines.map((name) => ({ value: name, label: name })),
          ]}
          onChange={(event) => {
            onFilters({ ...filters, machine: event.currentTarget.value, pages: 1 });
          }}
        />
        {state.status === "ready" && state.reloading && <Loader size="sm" aria-label="Refreshing" />}
      </Group>
      {chosen !== undefined && (
        <Group>
          <ConfirmButton
            label="Delete all sessions of this project"
            title="Delete all sessions of this project?"
            message={`This deletes every session of ${projectLabel(chosen.project)} from every machine: ${counted(chosen.sessions, "session")}, ${formatBytes(chosen.bytes)}. It cannot be undone, and these sessions do not come back when they are resumed. Their corrections under Habits are deleted too.`}
            confirmLabel="Delete sessions"
            danger
            redTrigger
            loading={deleting}
            onConfirm={() => {
              void deleteProject(chosen.project);
            }}
          />
        </Group>
      )}
      {deleteError !== null && (
        <Alert color="red" title="The sessions could not be deleted">
          {deleteError}
        </Alert>
      )}
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          {state.data.sessions.length === 0 &&
            (project === "" && machine === "" ? (
              <EmptyState
                icon={<IconMessages aria-hidden />}
                title="No sessions yet"
                text="A machine sends sessions only for the projects listed under sessions in its agent config."
              />
            ) : (
              <EmptyState
                icon={<IconMessages aria-hidden />}
                title="No sessions to show"
                text="No session matches these filters."
              />
            ))}
          {groupByDay(state.data.sessions.map((session) => session.last_at)).map((group) => (
            <Stack key={group.label} gap="xs" component="section">
              <Title order={3} size="h4">
                {group.label}
              </Title>
              <Paper withBorder style={{ overflow: "hidden" }}>
                {state.data.sessions.slice(group.start, group.end).map((session) => (
                  <SessionRow
                    key={session.id}
                    session={session}
                    selected={session.id === selected}
                    onOpen={onOpen}
                  />
                ))}
              </Paper>
            </Stack>
          ))}
          {state.data.sessions.length < state.data.total && (
            <Button
              variant="default"
              loading={state.reloading}
              onClick={() => {
                onFilters({ ...filters, pages: pages + 1 });
                state.reload();
              }}
            >
              Load older
            </Button>
          )}
        </>
      )}
    </Stack>
  );
};
