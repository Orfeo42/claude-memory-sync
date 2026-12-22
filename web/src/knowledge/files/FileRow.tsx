import { Anchor, Badge, Text, Tooltip } from "@mantine/core";
import type { JSX } from "react";
import { projectLabel } from "../../graphStyle";
import { hrefFor } from "../../route";
import type { GraphNode } from "../../types";
import { Bytes } from "../../ui/Bytes";
import { RelativeTime } from "../../ui/RelativeTime";
import classes from "./files.module.css";
import { KIND_LABELS, counted, isoFromUnix } from "./labels";

type Props = {
  node: GraphNode;
};

export const FileRow = ({ node }: Props): JSX.Element => (
  <li className={classes.row}>
    <div className={classes.title}>
      <Anchor
        className={classes.link}
        href={hrefFor({ section: "knowledge", page: "files", path: node.id })}
        fw={600}
      >
        {node.name}
      </Anchor>
      <Text c="dimmed" lineClamp={1}>
        {node.description}
      </Text>
    </div>
    <div className={classes.meta}>
      <Badge variant="light" className={classes.kind}>
        {KIND_LABELS[node.kind]}
      </Badge>
      {node.project === "" ? (
        <Text size="sm" c="dimmed">
          Global
        </Text>
      ) : (
        <Tooltip label={node.project} events={{ hover: true, focus: true, touch: true }}>
          <Text size="sm" className={classes.above} truncate tabIndex={0}>
            {projectLabel(node.project)}
          </Text>
        </Tooltip>
      )}
      <Text size="sm" className={classes.number}>
        <Bytes value={node.bytes} />
      </Text>
      <Text size="sm" className={classes.number}>
        {counted(node.uses, "use")}
      </Text>
      <Text size="sm" className={classes.number}>
        {counted(node.connections, "link")}
      </Text>
      <Text size="sm" c="dimmed" className={classes.above}>
        <RelativeTime value={isoFromUnix(node.last_commit)} />
      </Text>
    </div>
  </li>
);
