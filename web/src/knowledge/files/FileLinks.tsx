import { Anchor, Badge, Card, Group, List, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { Neighbour, NodeDetail } from "../../types";
import { fileName } from "./labels";

type LinkListProps = {
  title: string;
  links: readonly Neighbour[];
};

const LinkList = ({ title, links }: LinkListProps): JSX.Element => (
  <Stack gap={4}>
    <Title order={4}>{title}</Title>
    {links.length === 0 ? (
      <Text c="dimmed">None</Text>
    ) : (
      <List listStyleType="none" spacing={4}>
        {links.map((link) => (
          <List.Item key={`${link.edge_kind}:${link.id}`}>
            <Anchor
              href={hrefFor(
                link.kind === "project"
                  ? { section: "knowledge", page: "network", id: link.id }
                  : { section: "knowledge", page: "files", path: link.id },
              )}
            >
              {link.name}
            </Anchor>
          </List.Item>
        ))}
      </List>
    )}
  </Stack>
);

type Props = {
  detail: NodeDetail | null;
  siblings: readonly string[];
};

export const FileLinks = ({ detail, siblings }: Props): JSX.Element => (
  <Stack gap="md">
    {siblings.length === 0 ? null : (
      <Card withBorder component="section" aria-label="Other files in this skill">
        <Stack gap={4}>
          <Title order={4}>Other files in this skill</Title>
          <List listStyleType="none" spacing={4}>
            {siblings.map((path) => (
              <List.Item key={path}>
                <Anchor href={hrefFor({ section: "knowledge", page: "files", path })} title={path}>
                  {fileName(path)}
                </Anchor>
              </List.Item>
            ))}
          </List>
        </Stack>
      </Card>
    )}
    {detail === null ? null : (
      <Card withBorder component="section" aria-label="Links">
        <Stack gap="md">
          <LinkList title="Links to" links={detail.links_out} />
          <LinkList title="Linked from" links={detail.links_in} />
          {detail.broken.length === 0 ? null : (
            <Stack gap={4}>
              <Title order={4}>Broken links</Title>
              {detail.broken.map((target) => (
                <Group key={target} gap="xs" wrap="nowrap">
                  <Badge color="red" variant="light">
                    Missing
                  </Badge>
                  <Text truncate title={target}>
                    {target}
                  </Text>
                </Group>
              ))}
            </Stack>
          )}
          {detail.node.topic_ids.length === 0 ? null : (
            <Stack gap={4}>
              <Title order={4}>Topics</Title>
              <Group gap="sm">
                {detail.node.topic_ids.map((id, index) => (
                  <Anchor key={id} href={hrefFor({ section: "knowledge", page: "files", path: id })}>
                    {detail.node.topics[index]}
                  </Anchor>
                ))}
              </Group>
            </Stack>
          )}
        </Stack>
      </Card>
    )}
  </Stack>
);
