import { Code, Group, Stack, Text } from "@mantine/core";
import type { JSX } from "react";
import type { SyncPatterns } from "../../types";

type Props = {
  title: string;
  patterns: SyncPatterns;
};

export const PatternList = ({ title, patterns }: Props): JSX.Element => (
  <Stack gap={4}>
    <Text fw={600}>{title}</Text>
    {(["include", "exclude"] as const).map((field) => (
      <Group key={field} gap="xs">
        <Text c="dimmed">{field === "include" ? "Include:" : "Exclude:"}</Text>
        {patterns[field].length === 0 ? <Text>none</Text> : null}
        {patterns[field].map((pattern) => (
          <Code key={pattern} fz="sm" style={{ overflowWrap: "anywhere" }}>
            {pattern}
          </Code>
        ))}
      </Group>
    ))}
  </Stack>
);
