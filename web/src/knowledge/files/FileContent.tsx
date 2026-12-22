import { Accordion, Code, SegmentedControl, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { stripFrontmatter } from "../../format";
import { Markdown } from "../../ui/Markdown";
import classes from "./files.module.css";

const VIEWS = ["Rendered", "Raw"] as const;

type Props = {
  path: string;
  content: string;
};

export const FileContent = ({ path, content }: Props): JSX.Element => {
  const [view, setView] = useState<(typeof VIEWS)[number]>("Rendered");

  if (!path.endsWith(".md")) {
    return (
      <Code block fz="sm" className={classes.source}>
        {content}
      </Code>
    );
  }
  const body = stripFrontmatter(content);
  const frontmatter = content.slice(0, content.length - body.length).trim();

  return (
    <Stack gap="md" align="flex-start">
      <SegmentedControl
        aria-label="View"
        data={[...VIEWS]}
        value={view}
        onChange={(value) => {
          setView(value === "Raw" ? "Raw" : "Rendered");
        }}
      />
      {view === "Raw" ? (
        <Code block fz="sm" w="100%" className={classes.source}>
          {content}
        </Code>
      ) : (
        <Stack gap="md" w="100%" className={classes.prose}>
          {frontmatter === "" ? null : (
            <Accordion variant="contained" maw="75ch">
              <Accordion.Item value="frontmatter">
                <Accordion.Control>
                  <Text>Frontmatter</Text>
                </Accordion.Control>
                <Accordion.Panel>
                  <Code block fz="sm" className={classes.source}>
                    {frontmatter.replace(/^---\r?\n|\r?\n---$/g, "")}
                  </Code>
                </Accordion.Panel>
              </Accordion.Item>
            </Accordion>
          )}
          <Markdown content={body} />
        </Stack>
      )}
    </Stack>
  );
};
