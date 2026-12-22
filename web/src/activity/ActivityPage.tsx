import { Box, SegmentedControl } from "@mantine/core";
import { IconListDetails } from "@tabler/icons-react";
import { useLayoutEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import { EmptyState } from "../ui/EmptyState";
import { PageHeader } from "../ui/PageHeader";
import classes from "./ActivityPage.module.css";
import { ChangeList } from "./ChangeList";
import type { ChangeFilter } from "./ChangeList";
import { RunDetail } from "./RunDetail";
import { RunList } from "./RunList";
import type { RunFilters } from "./RunList";

const WIDE_QUERY = "(min-width: 62em)";
const VIEWS = [
  { value: "runs", label: "Runs" },
  { value: "changes", label: "Changes" },
] as const;

type View = (typeof VIEWS)[number]["value"];

type Props = {
  id: string | null;
};

export const ActivityPage = ({ id }: Props): JSX.Element => {
  const [view, setView] = useState<View>("runs");
  const [runFilters, setRunFilters] = useState<RunFilters>({
    flow: "",
    status: "",
    hideIdle: true,
    pages: 1,
  });
  const [changeFilter, setChangeFilter] = useState<ChangeFilter>("all");
  const listScroll = useRef(0);
  const shown = id === null ? view : "runs";

  useLayoutEffect(() => {
    if (!window.matchMedia(WIDE_QUERY).matches) {
      window.scrollTo(0, id === null ? listScroll.current : 0);
    }
  }, [id]);

  return (
    <>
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
              if (next !== undefined) {
                setView(next.value);
                window.location.hash = hrefFor({ section: "activity", id: null });
              }
            }}
          />
        }
      />
      {shown === "changes" ? (
        <ChangeList filter={changeFilter} onFilter={setChangeFilter} />
      ) : (
        <div className={classes.split}>
          <Box miw={0} {...(id === null ? {} : { visibleFrom: "md" })}>
            <RunList
              filters={runFilters}
              selected={id}
              onFilters={setRunFilters}
              onOpen={() => {
                if (id === null) {
                  listScroll.current = window.scrollY;
                }
              }}
            />
          </Box>
          {id === null ? (
            <Box visibleFrom="md" className={classes.panel}>
              <EmptyState
                icon={<IconListDetails aria-hidden />}
                title="Pick a run"
                text="Its changes and steps appear here."
              />
            </Box>
          ) : (
            <Box miw={0} className={classes.panel}>
              <RunDetail key={id} id={id} />
            </Box>
          )}
        </div>
      )}
    </>
  );
};
