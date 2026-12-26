import { Button, Group, Loader, NativeSelect, NavLink, Paper, Stack, Text } from "@mantine/core";
import { IconRepeat } from "@tabler/icons-react";
import type { JSX } from "react";
import { listRepeats } from "../api";
import { counted } from "../knowledge/files/labels";
import { hrefFor } from "../route";
import type { RepeatKind } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { projectLabel } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import classes from "./ActivityPage.module.css";
import { REPEAT_KINDS } from "./labels";

const PAGE_SIZE = 50;
const REFRESH_MS = 30_000;
const EXAMPLE_LINES = 3;

export type RepeatFilters = {
  kind: "" | RepeatKind;
  project: string;
  show: "current" | "dismissed";
  pages: number;
};

type Props = {
  filters: RepeatFilters;
  selected: string | null;
  revision: number;
  onFilters: (filters: RepeatFilters) => void;
  onOpen: () => void;
};

export const RepeatList = ({
  filters,
  selected,
  revision,
  onFilters,
  onOpen,
}: Props): JSX.Element => {
  const { kind, project, show, pages } = filters;
  const state = useLoad(
    async (signal) => {
      const query = {
        limit: PAGE_SIZE,
        dismissed: show === "dismissed",
        ...(kind === "" ? {} : { kind }),
        ...(project === "" ? {} : { project }),
      };
      let listing = await listRepeats({ ...query, offset: 0 }, signal);
      const candidates = [...listing.candidates];
      for (let page = 1; page < pages && candidates.length < listing.total; page += 1) {
        listing = await listRepeats({ ...query, offset: candidates.length }, signal);
        candidates.push(...listing.candidates);
      }
      return { ...listing, candidates };
    },
    [kind, project, show, revision],
  );

  useAutoReload(
    state.status === "error" ? state.retry : state.status === "ready" && !state.reloading ? state.reload : null,
    REFRESH_MS,
  );

  const projects = state.status === "ready" ? state.data.projects : [];

  return (
    <Stack gap="md">
      <Group gap="md" align="flex-end">
        <NativeSelect
          label="Kind"
          value={kind}
          data={[
            { value: "", label: "All" },
            { value: "error", label: "Errors" },
            { value: "sequence", label: "Commands" },
          ]}
          onChange={(event) => {
            const value = event.currentTarget.value;
            onFilters({
              ...filters,
              kind: value === "error" || value === "sequence" ? value : "",
              pages: 1,
            });
          }}
        />
        <NativeSelect
          label="Project"
          value={project}
          data={[
            { value: "", label: "All projects" },
            ...projects.map((name) => ({ value: name, label: projectLabel(name) })),
          ]}
          onChange={(event) => {
            onFilters({ ...filters, project: event.currentTarget.value, pages: 1 });
          }}
        />
        <NativeSelect
          label="Show"
          value={show}
          data={[
            { value: "current", label: "Current" },
            { value: "dismissed", label: "Dismissed" },
          ]}
          onChange={(event) => {
            onFilters({
              ...filters,
              show: event.currentTarget.value === "dismissed" ? "dismissed" : "current",
              pages: 1,
            });
          }}
        />
        {state.status === "ready" && state.reloading && <Loader size="sm" aria-label="Refreshing" />}
      </Group>
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          {state.data.candidates.length === 0 &&
            (kind !== "" || project !== "" ? (
              <EmptyState
                icon={<IconRepeat aria-hidden />}
                title="Nothing to show"
                text="Nothing repeated matches these filters."
              />
            ) : show === "dismissed" ? (
              <EmptyState
                icon={<IconRepeat aria-hidden />}
                title="Nothing dismissed"
                text="A dismissed error or command sequence is listed here until it is restored."
              />
            ) : (
              <EmptyState
                icon={<IconRepeat aria-hidden />}
                title="Nothing repeats yet"
                text={`An error or command sequence is listed once it appears in at least ${counted(state.data.min_sessions, "session")}. ${counted(state.data.sessions_read, "session")} ${state.data.sessions_read === 1 ? "was" : "were"} read.`}
              />
            ))}
          {state.data.candidates.length > 0 && (
            <Paper withBorder style={{ overflow: "hidden" }}>
              {state.data.candidates.map((candidate) => (
                <NavLink
                  key={candidate.id}
                  className={classes.row}
                  href={hrefFor({ section: "activity", view: "repeated", id: candidate.id })}
                  active={candidate.id === selected}
                  aria-current={candidate.id === selected ? "true" : undefined}
                  onClick={onOpen}
                  label={
                    <Stack component="span" gap={2}>
                      <Text span size="sm" fw={600}>
                        {REPEAT_KINDS[candidate.kind]}
                      </Text>
                      <Text
                        span
                        ff="monospace"
                        lineClamp={EXAMPLE_LINES}
                        style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
                      >
                        {candidate.example}
                      </Text>
                    </Stack>
                  }
                  description={
                    <Text span>
                      {[
                        counted(candidate.sessions, "session"),
                        counted(candidate.projects.length, "project"),
                        counted(candidate.count, "time"),
                      ].join(" · ")}
                      {" · last seen "}
                      <RelativeTime value={candidate.last_at} />
                    </Text>
                  }
                />
              ))}
            </Paper>
          )}
          {state.data.candidates.length < state.data.total && (
            <Button
              variant="default"
              loading={state.reloading}
              onClick={() => {
                onFilters({ ...filters, pages: pages + 1 });
                state.reload();
              }}
            >
              Load more
            </Button>
          )}
        </>
      )}
    </Stack>
  );
};
