import { Anchor, List, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { PageRef, TopicPage } from "../../types";
import { projectLabel } from "../../ui/names";

type RefLinkProps = {
  item: PageRef;
};

const RefLink = ({ item }: RefLinkProps): JSX.Element => (
  <Anchor href={hrefFor({ section: "knowledge", page: "network", id: item.id })}>{item.name}</Anchor>
);

type Props = {
  page: TopicPage;
};

export const TopicPageView = ({ page }: Props): JSX.Element => (
  <Stack gap="md">
    {page.parent !== undefined && (
      <Text>
        Part of <RefLink item={page.parent} />
      </Text>
    )}
    <Stack gap="xs" component="section" aria-label="Facts">
      <Title order={4}>Facts</Title>
      {page.facts.length === 0 ? (
        <Text c="dimmed">No consolidated facts yet.</Text>
      ) : (
        <List spacing="xs">
          {page.facts.map((fact) => (
            <List.Item key={fact.text}>
              <Text>{fact.text}</Text>
              <Text size="sm" c="dimmed">
                Sources:{" "}
                {fact.sources.map((source, index) => (
                  <span key={source.id}>
                    {index > 0 && ", "}
                    <RefLink item={source} />
                  </span>
                ))}
              </Text>
            </List.Item>
          ))}
        </List>
      )}
    </Stack>
    {page.children.length > 0 && (
      <Stack gap="xs" component="section" aria-label="Sub-topics">
        <Title order={4}>Sub-topics</Title>
        <List spacing="xs">
          {page.children.map((child) => (
            <List.Item key={child.id}>
              <RefLink item={child} /> <Text span>{child.description}</Text>
            </List.Item>
          ))}
        </List>
      </Stack>
    )}
    {page.related.length > 0 && (
      <Stack gap="xs" component="section" aria-label="Related">
        <Title order={4}>Related</Title>
        <List spacing="xs">
          {page.related.map((item) => (
            <List.Item key={item.id}>
              <RefLink item={item} /> <Text span>{item.reason}</Text>
            </List.Item>
          ))}
        </List>
      </Stack>
    )}
    {page.notes.length > 0 && (
      <Stack gap="xs" component="section" aria-label="Notes">
        <Title order={4}>Notes</Title>
        <List spacing="xs">
          {page.notes.map((note) => (
            <List.Item key={note.id}>
              <RefLink item={note} /> <Text span>{note.description}</Text>{" "}
              <Text span size="sm" c="dimmed">
                {projectLabel(note.project)}
              </Text>
            </List.Item>
          ))}
        </List>
      </Stack>
    )}
  </Stack>
);
