import { Anchor, Code, Group, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { FootprintRule } from "../../types";
import { Bytes } from "../../ui/Bytes";

type RuleListProps = {
  title: string;
  rules: readonly FootprintRule[];
};

const RuleList = ({ title, rules }: RuleListProps): JSX.Element => (
  <Stack gap="xs" component="section" aria-label={title}>
    <Title order={4}>{title}</Title>
    {rules.length === 0 ? <Text c="dimmed">None</Text> : null}
    {rules.map((rule) => (
      <Stack key={rule.path} gap={4}>
        <Group justify="space-between" wrap="nowrap" gap="sm">
          <Anchor
            href={hrefFor({ section: "knowledge", page: "files", path: rule.path })}
            style={{ overflowWrap: "anywhere" }}
          >
            {rule.name}
          </Anchor>
          <Text c="dimmed" style={{ whiteSpace: "nowrap" }}>
            <Bytes value={rule.bytes} />
          </Text>
        </Group>
        {rule.applies_to === undefined ? null : (
          <Group gap={4}>
            {rule.applies_to.map((pattern) => (
              <Code key={pattern} fz="sm" style={{ overflowWrap: "anywhere" }}>
                {pattern}
              </Code>
            ))}
          </Group>
        )}
      </Stack>
    ))}
  </Stack>
);

type Props = {
  unconditional: readonly FootprintRule[];
  scoped: readonly FootprintRule[];
};

export const RuleLinks = ({ unconditional, scoped }: Props): JSX.Element => (
  <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xl">
    <RuleList title="Always loaded" rules={unconditional} />
    <RuleList title="Loaded for matching files" rules={scoped} />
  </SimpleGrid>
);
