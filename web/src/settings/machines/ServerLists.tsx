import { Anchor, Paper, Stack, Text, Title } from "@mantine/core";
import { useId } from "react";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { SyncPatterns } from "../../types";
import { PatternList } from "./PatternList";

export const ServerLists = ({ server }: { server: SyncPatterns }): JSX.Element => {
  const headingId = useId();

  return (
    <Paper component="section" withBorder p="lg" aria-labelledby={headingId}>
      <Stack gap="sm">
        <Title order={3} id={headingId}>
          What the server takes in
        </Title>
        <Text c="dimmed">
          Change these under{" "}
          <Anchor href={hrefFor({ section: "settings", page: "general" })} underline="always">
            General
          </Anchor>
          , in the Sync section.
        </Text>
        <PatternList title="Server lists" patterns={server} />
      </Stack>
    </Paper>
  );
};
