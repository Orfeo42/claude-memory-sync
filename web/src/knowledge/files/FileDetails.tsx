import { Anchor, Badge, Code, Group, Stack, Text, Tooltip } from "@mantine/core";
import type { JSX } from "react";
import { projectLabel } from "../../graphStyle";
import { hrefFor } from "../../route";
import type { GraphNode, LibraryFile } from "../../types";
import { Bytes } from "../../ui/Bytes";
import { CodePath } from "../../ui/CodePath";
import { RelativeTime } from "../../ui/RelativeTime";
import { KIND_LABELS, counted, isoFromUnix } from "./labels";

type Props = {
  path: string;
  node: GraphNode | undefined;
  entry: LibraryFile | undefined;
};

export const FileDetails = ({ path, node, entry }: Props): JSX.Element => {
  const kind = node?.kind ?? entry?.kind;
  const bytes = node?.bytes ?? entry?.bytes;
  const uses = node?.uses ?? entry?.uses;

  return (
    <Stack gap="xs" mb="md">
      <Group gap="md">
        {kind === undefined ? null : <Badge variant="light">{KIND_LABELS[kind]}</Badge>}
        {node === undefined || node.project === "" ? null : (
          <Tooltip label={node.project} events={{ hover: true, focus: true, touch: true }}>
            <Text tabIndex={0}>{projectLabel(node.project)}</Text>
          </Tooltip>
        )}
        {bytes === undefined ? null : (
          <Text>
            <Bytes value={bytes} />
          </Text>
        )}
        {uses === undefined ? null : <Text>{counted(uses, "use")}</Text>}
        {node === undefined ? null : (
          <Text c="dimmed">
            Changed <RelativeTime value={isoFromUnix(node.last_commit)} />
          </Text>
        )}
        {entry?.pending_proposal === true ? (
          <Anchor href={hrefFor({ section: "inbox", id: null })}>
            <Badge color="yellow" variant="light">
              Review pending
            </Badge>
          </Anchor>
        ) : null}
      </Group>
      {entry === undefined ? null : (
        <Group gap="xs">
          {entry.scope === "always" ? <Text>Loaded in every session</Text> : null}
          {entry.scope === "on-demand" ? <Text>Loaded on demand</Text> : null}
          {entry.scope === "paths" ? (
            <>
              <Text>Loaded for files matching</Text>
              {entry.paths.map((pattern) => (
                <Code key={pattern} fz="sm">
                  {pattern}
                </Code>
              ))}
            </>
          ) : null}
        </Group>
      )}
      <div>
        <CodePath path={path} />
      </div>
    </Stack>
  );
};
