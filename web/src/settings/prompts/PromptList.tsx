import { Badge, Group, Paper, SimpleGrid, Stack, Text, Title, UnstyledButton } from "@mantine/core";
import { IconMessageCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import { listPrompts } from "../../api";
import { hrefFor } from "../../route";
import type { PromptSummary } from "../../types";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { RelativeTime } from "../../ui/RelativeTime";
import { useLoad } from "../../ui/useLoad";
import { keyInWords } from "../../ui/names";

const PromptSections = ({ prompts }: { prompts: readonly PromptSummary[] }): JSX.Element => (
  <Stack gap="xl">
    {[...new Set(prompts.map((prompt) => prompt.section))].map((section) => (
      <Stack key={section} gap="sm">
        <Title order={3}>{section}</Title>
        <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing="md">
          {prompts
            .filter((prompt) => prompt.section === section)
            .map((prompt) => (
              <UnstyledButton
                key={prompt.name}
                component="a"
                href={hrefFor({ section: "settings", page: "prompts", name: prompt.name })}
                h="100%"
              >
                <Paper withBorder p="md" h="100%">
                  <Stack gap="xs">
                    <Group justify="space-between" gap="sm">
                      <Text fw={700} size="lg" c="var(--mantine-color-anchor)">
                        {keyInWords(prompt.name)}
                      </Text>
                      {prompt.overridden ? <Badge variant="light">Changed</Badge> : null}
                    </Group>
                    <Text>{prompt.description}</Text>
                    {prompt.updated_at === null || prompt.updated_at === undefined ? null : (
                      <Text c="dimmed">
                        Edited <RelativeTime value={prompt.updated_at} />
                      </Text>
                    )}
                  </Stack>
                </Paper>
              </UnstyledButton>
            ))}
        </SimpleGrid>
      </Stack>
    ))}
  </Stack>
);

export const PromptList = (): JSX.Element => {
  const prompts = useLoad(listPrompts, []);

  return (
    <>
      <PageHeader title="Prompts" description="The instructions the server gives Claude." />
      {prompts.status === "loading" ? <Loading /> : null}
      {prompts.status === "error" ? (
        <ErrorState message={prompts.message} onRetry={prompts.retry} />
      ) : null}
      {prompts.status === "ready" && prompts.data.length === 0 ? (
        <EmptyState
          icon={<IconMessageCircle />}
          title="No prompts"
          text="The server reports no prompts."
        />
      ) : null}
      {prompts.status === "ready" ? <PromptSections prompts={prompts.data} /> : null}
    </>
  );
};
