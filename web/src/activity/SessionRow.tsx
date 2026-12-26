import { NavLink, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import { formatBytes } from "../format";
import { counted } from "../knowledge/files/labels";
import { hrefFor } from "../route";
import type { ExtractSession } from "../types";
import { projectLabel } from "../ui/names";
import classes from "./ActivityPage.module.css";
import { entryCount } from "./labels";
import { formatClock } from "./time";

type Props = {
  session: ExtractSession;
  selected: boolean;
  onOpen: () => void;
};

export const SessionRow = ({ session, selected, onOpen }: Props): JSX.Element => (
  <NavLink
    className={classes.row}
    href={hrefFor({ section: "activity", view: "sessions", id: session.id })}
    active={selected}
    aria-current={selected ? "true" : undefined}
    onClick={onOpen}
    label={
      <Text fw={600} span style={{ overflowWrap: "anywhere" }}>
        {session.title === "" ? "Untitled session" : session.title}
      </Text>
    }
    description={
      <Stack component="span" gap={2}>
        <Text span size="md" c="var(--mantine-color-text)">
          {projectLabel(session.project)} · {session.machine}
        </Text>
        {session.tool !== "" && <Text span>{session.tool}</Text>}
        <Text span>
          {[
            entryCount(session.entries),
            ...(session.subagents > 0 ? [counted(session.subagents, "subagent")] : []),
            formatBytes(session.bytes),
          ].join(" · ")}
        </Text>
      </Stack>
    }
    rightSection={
      <Text span size="sm" fw={500}>
        {formatClock(session.last_at)}
      </Text>
    }
  />
);
