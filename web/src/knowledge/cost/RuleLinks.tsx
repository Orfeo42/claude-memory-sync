import { Anchor, Group, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { LibraryFile } from "../../types";
import { Bytes } from "../../ui/Bytes";

type RuleListProps = {
  title: string;
  rules: readonly LibraryFile[];
};

const RuleList = ({ title, rules }: RuleListProps): JSX.Element => (
  <Stack gap="xs" component="section" aria-label={title}>
    <Title order={4}>{title}</Title>
    {rules.length === 0 ? <Text c="dimmed">None</Text> : null}
    {rules.map((rule) => (
      <Group key={rule.path} justify="space-between" wrap="nowrap" gap="sm">
        <Anchor
          href={hrefFor({ section: "knowledge", page: "files", path: rule.path })}
          style={{ overflowWrap: "anywhere" }}
        >
          {rule.name}
        </Anchor>
        <Text c="dimmed">
          <Bytes value={rule.bytes} />
        </Text>
      </Group>
    ))}
  </Stack>
);

type Props = {
  files: readonly LibraryFile[];
};

export const RuleLinks = ({ files }: Props): JSX.Element => (
  <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xl">
    <RuleList
      title="Always loaded"
      rules={files.filter((file) => file.kind === "rule" && file.scope === "always")}
    />
    <RuleList
      title="Loaded for matching files"
      rules={files.filter((file) => file.kind === "rule" && file.scope === "paths")}
    />
  </SimpleGrid>
);
