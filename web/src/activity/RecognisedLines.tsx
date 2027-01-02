import { List, Stack, Text } from "@mantine/core";
import type { JSX } from "react";

type Props = {
  signs: readonly string[];
  notThis: readonly string[];
};

export const RecognisedLines = ({ signs, notThis }: Props): JSX.Element => (
  <Stack gap="sm" mt="sm">
    {[
      { title: "Signs", lines: signs },
      { title: "Not this", lines: notThis },
    ].map(({ title, lines }) =>
      lines.length === 0 ? null : (
        <Stack key={title} gap={4}>
          <Text fw={600}>{title}</Text>
          <List>
            {lines.map((line) => (
              <List.Item key={line}>{line}</List.Item>
            ))}
          </List>
        </Stack>
      ),
    )}
  </Stack>
);
