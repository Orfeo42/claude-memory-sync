import { Anchor, Badge, Group, Paper, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { useId } from "react";
import type { JSX } from "react";
import { listPrompts } from "../../api";
import { hrefFor } from "../../route";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { keyInWords } from "../../ui/names";
import { useLoad } from "../../ui/useLoad";

export const ChatPrompts = (): JSX.Element => {
  const headingId = useId();
  const prompts = useLoad(listPrompts, []);
  const chat =
    prompts.status === "ready" ? prompts.data.filter((prompt) => prompt.flow === null) : [];

  return (
    <Stack component="section" gap="sm" mt="xl" aria-labelledby={headingId}>
      <Title order={3} id={headingId}>
        Chat prompts
      </Title>
      {prompts.status === "loading" ? <Loading /> : null}
      {prompts.status === "error" ? (
        <ErrorState message={prompts.message} onRetry={prompts.retry} />
      ) : null}
      {prompts.status === "ready" && chat.length === 0 ? (
        <Text c="dimmed">The server reports no chat prompts.</Text>
      ) : null}
      <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing="md">
        {chat.map((prompt) => (
          <Paper key={prompt.name} withBorder p="md">
            <Stack gap="xs">
              <Group justify="space-between" gap="sm">
                <Anchor
                  fw={700}
                  size="lg"
                  href={hrefFor({ section: "settings", page: "prompts", name: prompt.name })}
                >
                  {keyInWords(prompt.name)}
                </Anchor>
                {prompt.overridden ? <Badge variant="light">Changed</Badge> : null}
              </Group>
              <Text>{prompt.description}</Text>
            </Stack>
          </Paper>
        ))}
      </SimpleGrid>
    </Stack>
  );
};
