import { Divider, Group, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import type { SyncRoot } from "../../types";
import { CodePath } from "../../ui/CodePath";
import { PatternList } from "./PatternList";

const KINDS = {
  claude: "Claude folder",
  plain: "Plain folder",
};

export const RootLists = ({ roots }: { roots: readonly SyncRoot[] }): JSX.Element => (
  <Stack gap="md">
    {roots.length === 0 ? <Text>No roots configured</Text> : null}
    {roots.map((root) => (
      <Stack key={root.name} gap="xs">
        <Divider />
        <Group gap="sm">
          <Title order={4}>{root.name}</Title>
          <Text c="dimmed">{KINDS[root.kind]}</Text>
          <CodePath path={root.path} />
        </Group>
        <PatternList title="Send" patterns={root.send} />
        <PatternList title="Receive" patterns={root.receive} />
      </Stack>
    ))}
  </Stack>
);
