import { Badge, Button, Code, Group, Paper, SegmentedControl, Stack, Text } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useState } from "react";
import type { JSX } from "react";
import { stripFrontmatter } from "../format";
import type { FileChange, ProposalFile } from "../types";
import { CodePath } from "../ui/CodePath";
import { Diff } from "../ui/Diff";
import { Markdown } from "../ui/Markdown";
import classes from "./Inbox.module.css";
import { RemovedFile } from "./RemovedFile";

const CHANGES: Record<Exclude<FileChange, "">, { label: string; color: string }> = {
  new: { label: "New", color: "green.9" },
  changed: { label: "Changed", color: "indigo" },
  deleted: { label: "Deleted", color: "red" },
  unchanged: { label: "No change", color: "gray" },
};

type Props = {
  file: ProposalFile;
};

export const ProposalFileCard = ({ file }: Props): JSX.Element => {
  const [chosen, setChosen] = useState("");
  const [removedShown, { toggle }] = useDisclosure(false);
  const deleted = file.delete === true;
  const change = file.change === undefined || file.change === "" ? null : CHANGES[file.change];
  const diff = file.diff ?? "";
  const markdown = file.target_path.endsWith(".md");
  const body = stripFrontmatter(file.content);
  const frontmatter = file.content.slice(0, file.content.length - body.length).trim();
  const views = [
    ...(diff !== "" ? [{ value: "changes", label: "Changes" }] : []),
    ...(markdown ? [{ value: "rendered", label: "Rendered" }] : []),
    { value: "source", label: "Source" },
  ];
  const initial =
    diff !== "" && file.change !== "new" ? "changes" : markdown ? "rendered" : "source";
  const view = views.some((option) => option.value === chosen) ? chosen : initial;
  const changes = (
    <div className={classes.diff}>
      <Diff text={diff} label={`Changes to ${file.target_path}`} />
    </div>
  );

  return (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Group justify="space-between" gap="sm">
          <Group gap="xs">
            <CodePath path={file.target_path} />
            {change !== null && (
              <Badge color={change.color} variant="outline">
                {change.label}
              </Badge>
            )}
          </Group>
          {!deleted && views.length > 1 && (
            <SegmentedControl
              aria-label={`View of ${file.target_path}`}
              data={views}
              value={view}
              onChange={setChosen}
            />
          )}
        </Group>
        {file.note !== undefined && file.note !== "" && <Text size="sm">{file.note}</Text>}
        {deleted ? (
          <Stack gap="sm" align="stretch">
            <Text c="dimmed">This file is removed when the proposal is applied.</Text>
            {diff !== "" ? (
              changes
            ) : (
              <>
                <Group>
                  <Button variant="default" onClick={toggle} aria-expanded={removedShown}>
                    {removedShown ? "Hide the removed file" : "Show the file that is removed"}
                  </Button>
                </Group>
                {removedShown && <RemovedFile path={file.target_path} />}
              </>
            )}
          </Stack>
        ) : view === "changes" ? (
          changes
        ) : view === "rendered" ? (
          <div className={classes.prose}>
            {frontmatter !== "" && (
              <Code block fz="sm" mb="sm">
                {frontmatter}
              </Code>
            )}
            <Markdown content={body} />
          </div>
        ) : (
          <Code block fz="sm" className={classes.source}>
            {file.content}
          </Code>
        )}
      </Stack>
    </Paper>
  );
};
