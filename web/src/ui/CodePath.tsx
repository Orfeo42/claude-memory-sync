import { Code, Tooltip } from "@mantine/core";
import type { JSX } from "react";

type Props = {
  path: string;
  truncate?: boolean;
};

export const CodePath = ({ path, truncate = false }: Props): JSX.Element => (
  <Tooltip
    label={path}
    multiline
    maw="90vw"
    events={{ hover: true, focus: true, touch: true }}
    style={{ overflowWrap: "anywhere" }}
  >
    <Code
      tabIndex={0}
      fz="sm"
      display="inline-block"
      maw="100%"
      style={
        truncate
          ? { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }
          : { overflowWrap: "anywhere" }
      }
    >
      {path}
    </Code>
  </Tooltip>
);
