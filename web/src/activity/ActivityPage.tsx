import { Box, SegmentedControl } from "@mantine/core";
import { useLayoutEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { SessionPlace } from "../route";
import { PageHeader } from "../ui/PageHeader";
import panes from "../ui/Panes.module.css";
import { ChangeList } from "./ChangeList";
import type { ChangeFilters } from "./ChangeList";
import { HabitDetail } from "./HabitDetail";
import { HabitList } from "./HabitList";
import { RepeatDetail } from "./RepeatDetail";
import { RepeatList } from "./RepeatList";
import type { RepeatFilters } from "./RepeatList";
import { RunDetail } from "./RunDetail";
import { RunList } from "./RunList";
import type { RunFilters } from "./RunList";
import { SessionDetail } from "./SessionDetail";
import { SessionList } from "./SessionList";
import type { SessionFilters } from "./SessionList";

const WIDE_QUERY = "(min-width: 62em)";
const VIEWS = [
  { value: "runs", label: "Runs" },
  { value: "changes", label: "Changes" },
  { value: "sessions", label: "Sessions" },
  { value: "repeated", label: "Repeated" },
  { value: "habits", label: "Habits" },
] as const;

type View = (typeof VIEWS)[number]["value"];

type Props = {
  view: "runs" | "sessions" | "repeated" | "habits";
  id: string | null;
  place?: SessionPlace | undefined;
};

export const ActivityPage = ({ view: routeView, id, place }: Props): JSX.Element => {
  const [view, setView] = useState<Exclude<View, "sessions" | "repeated" | "habits">>("runs");
  const [runFilters, setRunFilters] = useState<RunFilters>({
    flow: "",
    status: "",
    hideIdle: true,
    pages: 1,
  });
  const [changeFilters, setChangeFilters] = useState<ChangeFilters>({
    flow: "",
    undone: "all",
    pages: 1,
  });
  const [sessionFilters, setSessionFilters] = useState<SessionFilters>({
    project: "",
    machine: "",
    pages: 1,
  });
  const [sessionRevision, setSessionRevision] = useState(0);
  const [repeatFilters, setRepeatFilters] = useState<RepeatFilters>({
    kind: "",
    project: "",
    show: "current",
    pages: 1,
  });
  const [repeatRevision, setRepeatRevision] = useState(0);
  const [habitRevision, setHabitRevision] = useState(0);
  const listScroll = useRef(0);
  const runsShown = id === null ? view : "runs";
  const shown = routeView === "runs" ? runsShown : routeView;

  const keepScroll = (): void => {
    if (id === null) {
      listScroll.current = window.scrollY;
    }
  };

  const showSessionList = (): void => {
    window.location.hash = hrefFor({ section: "activity", view: "sessions", id: null });
  };

  const showRepeatList = (): void => {
    window.location.hash = hrefFor({ section: "activity", view: "repeated", id: null });
  };

  const showHabitList = (): void => {
    window.location.hash = hrefFor({ section: "activity", view: "habits", id: null });
  };

  useLayoutEffect(() => {
    if (!window.matchMedia(WIDE_QUERY).matches) {
      window.scrollTo(0, id === null ? listScroll.current : 0);
    }
  }, [id]);

  return (
    <div className={shown === "changes" ? undefined : panes.screen}>
      <PageHeader
        title="Activity"
        description="What the system did, and how to undo it."
        actions={
          <SegmentedControl
            size="md"
            aria-label="View"
            data={[...VIEWS]}
            value={shown}
            onChange={(value) => {
              const next = VIEWS.find((item) => item.value === value);
              if (next === undefined) {
                return;
              }
              listScroll.current = 0;
              if (next.value === "sessions") {
                showSessionList();
                return;
              }
              if (next.value === "repeated") {
                showRepeatList();
                return;
              }
              if (next.value === "habits") {
                showHabitList();
                return;
              }
              setView(next.value);
              window.location.hash = hrefFor({ section: "activity", view: "runs", id: null });
            }}
          />
        }
      />
      {shown === "changes" && <ChangeList filters={changeFilters} onFilters={setChangeFilters} />}
      {shown === "runs" && (
        <div className={panes.panes} data-open={id !== null || undefined}>
          <Box className={panes.pane} {...(id === null ? {} : { visibleFrom: "md" })}>
            <RunList
              filters={runFilters}
              selected={id}
              onFilters={setRunFilters}
              onOpen={keepScroll}
            />
          </Box>
          {id !== null && (
            <Box className={panes.pane}>
              <RunDetail key={id} id={id} />
            </Box>
          )}
        </div>
      )}
      {shown === "sessions" && (
        <div className={panes.panes} data-open={id !== null || undefined}>
          <Box className={panes.pane} {...(id === null ? {} : { visibleFrom: "md" })}>
            <SessionList
              filters={sessionFilters}
              selected={id}
              revision={sessionRevision}
              onFilters={setSessionFilters}
              onOpen={keepScroll}
              onProjectDeleted={() => {
                if (id !== null) {
                  showSessionList();
                }
              }}
            />
          </Box>
          {id !== null && (
            <Box className={panes.pane}>
              <SessionDetail
                key={id}
                id={id}
                place={place}
                onDeleted={() => {
                  setSessionRevision((current) => current + 1);
                  showSessionList();
                }}
              />
            </Box>
          )}
        </div>
      )}
      {shown === "repeated" && (
        <div className={panes.panes} data-open={id !== null || undefined}>
          <Box className={panes.pane} {...(id === null ? {} : { visibleFrom: "md" })}>
            <RepeatList
              filters={repeatFilters}
              selected={id}
              revision={repeatRevision}
              onFilters={setRepeatFilters}
              onOpen={keepScroll}
            />
          </Box>
          {id !== null && (
            <Box className={panes.pane}>
              <RepeatDetail
                key={id}
                id={id}
                onChanged={() => {
                  setRepeatRevision((current) => current + 1);
                  showRepeatList();
                }}
              />
            </Box>
          )}
        </div>
      )}
      {shown === "habits" && (
        <div className={panes.panes} data-open={id !== null || undefined}>
          <Box className={panes.pane} {...(id === null ? {} : { visibleFrom: "md" })}>
            <HabitList selected={id} revision={habitRevision} onOpen={keepScroll} />
          </Box>
          {id !== null && (
            <Box className={panes.pane}>
              <HabitDetail
                key={id}
                id={id}
                onChanged={() => {
                  setHabitRevision((current) => current + 1);
                }}
              />
            </Box>
          )}
        </div>
      )}
    </div>
  );
};
