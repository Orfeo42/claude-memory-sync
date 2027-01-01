import { Button, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { Markdown } from "./Markdown";

const DEFAULT_LIMIT = 1000;
const UNITS_PER_CHARACTER = 2;

type Props = {
  content: string;
  plain?: boolean;
  limit?: number;
  keepLineBreaks?: boolean;
};

export const LongText = ({
  content,
  plain = false,
  limit = DEFAULT_LIMIT,
  keepLineBreaks = true,
}: Props): JSX.Element => {
  const [open, setOpen] = useState(false);
  const head = Array.from(content.slice(0, limit * UNITS_PER_CHARACTER))
    .slice(0, limit)
    .join("");
  const long = head.length < content.length;
  const folded = long && !open;

  return (
    <Stack gap={4} miw={0}>
      {plain || folded ? (
        <Text style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>
          {folded ? head : content}
        </Text>
      ) : (
        <Markdown content={content} keepLineBreaks={keepLineBreaks} imagesAsText />
      )}
      {long && (
        <Button
          variant="subtle"
          style={{ alignSelf: "flex-start" }}
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
          }}
        >
          {open ? "Show less" : "Show all"}
        </Button>
      )}
    </Stack>
  );
};
