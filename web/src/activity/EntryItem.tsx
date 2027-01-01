import { Box, Button, Code, Group, Stack, Text } from "@mantine/core";
import { useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { formatTime } from "../format";
import type { ExtractEntry, ExtractEntryKind } from "../types";
import { LongText } from "../ui/LongText";
import classes from "./ActivityPage.module.css";

const COLLAPSED_LINES = 6;
const COLLAPSED_CHARACTERS = 600;
const MESSAGE_LIMIT = 4000;

const KIND_LABELS: Record<ExtractEntryKind, string> = {
  user: "User",
  assistant: "Assistant",
  tool_call: "Tool call",
  tool_output: "Tool output",
};

type Props = {
  entry: ExtractEntry;
  marked: boolean;
};

export const EntryItem = ({ entry, marked }: Props): JSX.Element => {
  const [expanded, setExpanded] = useState(false);
  const item = useRef<HTMLLIElement>(null);
  const { failed, kind, text, tool, time } = entry;
  const fromTool = kind === "tool_call" || kind === "tool_output";
  const long =
    fromTool &&
    (text.split("\n").length > COLLAPSED_LINES || text.length > COLLAPSED_CHARACTERS);
  const label = tool === undefined ? KIND_LABELS[kind] : `${KIND_LABELS[kind]}: ${tool}`;

  useEffect(() => {
    if (marked) {
      item.current?.scrollIntoView({ block: "center" });
    }
  }, [marked]);

  return (
    <Box
      component="li"
      ref={item}
      className={classes.entry}
      data-kind={kind}
      aria-current={marked ? "true" : undefined}
    >
      <Stack gap={4}>
        <Group justify="space-between" gap="sm">
          <Group gap="xs">
            <Text fw={600}>{label}</Text>
            {failed === true && <Text>failed</Text>}
          </Group>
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
          <LongText content={text} limit={MESSAGE_LIMIT} keepLineBreaks={false} />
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
