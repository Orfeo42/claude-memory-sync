import { Box, Button, Code, Group, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { formatTime } from "../format";
import type { ExtractEntry, ExtractEntryKind } from "../types";
import { Markdown } from "../ui/Markdown";
import classes from "./ActivityPage.module.css";

const COLLAPSED_LINES = 6;
const COLLAPSED_CHARACTERS = 600;

const KIND_LABELS: Record<ExtractEntryKind, string> = {
  user: "User",
  assistant: "Assistant",
  tool_call: "Tool call",
  tool_output: "Tool output",
};

type Props = {
  entry: ExtractEntry;
};

export const EntryItem = ({ entry }: Props): JSX.Element => {
  const [expanded, setExpanded] = useState(false);
  const { kind, text, tool, time } = entry;
  const fromTool = kind === "tool_call" || kind === "tool_output";
  const long =
    fromTool &&
    (text.split("\n").length > COLLAPSED_LINES || text.length > COLLAPSED_CHARACTERS);
  const label = tool === undefined ? KIND_LABELS[kind] : `${KIND_LABELS[kind]}: ${tool}`;

  return (
    <Box component="li" className={classes.entry} data-kind={kind}>
      <Stack gap={4}>
        <Group justify="space-between" gap="sm">
          <Text fw={600}>{label}</Text>
          <Text size="sm" c="dimmed">
            {formatTime(time)}
          </Text>
        </Group>
        {fromTool ? (
          <Code block fz="sm">
            <span className={classes.output} data-collapsed={(long && !expanded) || undefined}>
              {text}
            </span>
          </Code>
        ) : (
          <Markdown content={text} imagesAsText />
        )}
        {long && (
          <Button
            variant="default"
            aria-expanded={expanded}
            style={{ alignSelf: "flex-start" }}
            onClick={() => {
              setExpanded(!expanded);
            }}
          >
            {expanded ? "Show less" : "Show all"}
          </Button>
        )}
      </Stack>
    </Box>
  );
};
