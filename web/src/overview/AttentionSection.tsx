import { Anchor, Button, Card, Group, SimpleGrid, Stack, Text, ThemeIcon, Title } from "@mantine/core";
import { IconCircleCheck, IconInbox } from "@tabler/icons-react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { Attention } from "../types";
import { CodePath } from "../ui/CodePath";
import { EmptyState } from "../ui/EmptyState";
import { flowName } from "../ui/names";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";

type Props = {
  attention: Attention;
};

export const AttentionSection = ({ attention }: Props): JSX.Element => {
  const problemCards = [
    attention.failed_runs.length,
    attention.held_files.length,
    attention.machines_without_token.length,
    attention.broken_links,
  ].filter((count) => count > 0).length;

  return (
    <Stack component="section" gap="md" aria-labelledby="attention-title">
      <Title order={3} id="attention-title">
        Needs attention
      </Title>
      {attention.total === 0 ? (
        <Card withBorder>
          <EmptyState
            icon={<IconCircleCheck />}
            title="Nothing needs you"
            text="No proposals to review, no run problems and nothing held back."
          />
        </Card>
      ) : (
        <>
          {attention.pending_proposals > 0 && (
            <Card withBorder padding="lg" bg="var(--mantine-primary-color-light)">
              <Group justify="space-between" gap="md">
                <Group gap="md" wrap="nowrap">
                  <ThemeIcon size="xl" radius="xl" aria-hidden>
                    <IconInbox />
                  </ThemeIcon>
                  <Stack gap={4}>
                    <Title order={4}>
                      {attention.pending_proposals === 1
                        ? "1 proposal is waiting for you"
                        : `${String(attention.pending_proposals)} proposals are waiting for you`}
                    </Title>
                    <Text>Approve or reject the suggested changes.</Text>
                  </Stack>
                </Group>
                <Button component="a" size="md" href={hrefFor({ section: "inbox", id: null })}>
                  Review in Inbox
                </Button>
              </Group>
            </Card>
          )}
          {attention.pending_habit_suggestions > 0 && (
            <Card withBorder padding="lg" bg="var(--mantine-primary-color-light)">
              <Group justify="space-between" gap="md">
                <Group gap="md" wrap="nowrap">
                  <ThemeIcon size="xl" radius="xl" aria-hidden>
                    <IconInbox />
                  </ThemeIcon>
                  <Stack gap={4}>
                    <Title order={4}>
                      {attention.pending_habit_suggestions === 1
                        ? "1 habit suggestion is waiting for you"
                        : `${String(attention.pending_habit_suggestions)} habit suggestions are waiting for you`}
                    </Title>
                    <Text>Approve or reject the suggested habits.</Text>
                  </Stack>
                </Group>
                <Button component="a" size="md" href={hrefFor({ section: "inbox", id: null })}>
                  Review in Inbox
                </Button>
              </Group>
            </Card>
          )}
          <SimpleGrid cols={{ base: 1, md: problemCards === 1 ? 1 : 2 }} spacing="md">
            {attention.failed_runs.length > 0 && (
              <Card withBorder>
                <Stack gap="md">
                  <Title order={4}>Last run had problems</Title>
                  {attention.failed_runs.map((run) => (
                    <Stack key={run.id} gap={4} align="flex-start">
                      <Group gap="sm">
                        <Text fw={600}>{flowName(run.flow)}</Text>
                        <StatusBadge status={run.status} />
                        <Text c="dimmed">
                          <RelativeTime value={run.started_at} />
                        </Text>
                      </Group>
                      {typeof run.error === "string" && run.error !== "" && (
                        <Text lineClamp={2} style={{ overflowWrap: "anywhere" }}>
                          {run.error.split("\n")[0]}
                        </Text>
                      )}
                      <Anchor
                        href={hrefFor({ section: "activity", view: "runs", id: run.id })}
                        aria-label={`Open the unsuccessful ${flowName(run.flow)} run`}
                      >
                        Open run
                      </Anchor>
                    </Stack>
                  ))}
                </Stack>
              </Card>
            )}
            {attention.held_files.length > 0 && (
              <Card withBorder>
                <Stack gap="md" align="flex-start">
                  <Title order={4}>Held files</Title>
                  <Text>The server could not take these in. They stay on the machine.</Text>
                  <Stack gap="sm" component="ul" m={0} p={0} w="100%" style={{ listStyle: "none" }}>
                    {attention.held_files.map((file) => (
                      <Stack key={`${file.machine}/${file.path}`} component="li" gap={2} align="flex-start">
                        <Group gap="sm">
                          <Text fw={600}>{file.machine}</Text>
                          <CodePath path={file.path} />
                        </Group>
                        <Text c="dimmed">{file.reason}</Text>
                      </Stack>
                    ))}
                  </Stack>
                  <Anchor href={hrefFor({ section: "settings", page: "machines" })}>View machines</Anchor>
                </Stack>
              </Card>
            )}
            {attention.machines_without_token.length > 0 && (
              <Card withBorder>
                <Stack gap="sm" align="flex-start">
                  <Title order={4}>Machines without a token</Title>
                  <Text>These machines never got an access token, so they cannot sign in:</Text>
                  <Text fw={600}>{attention.machines_without_token.join(", ")}</Text>
                  <Anchor href={hrefFor({ section: "settings", page: "machines" })}>Issue a token</Anchor>
                </Stack>
              </Card>
            )}
            {attention.broken_links > 0 && (
              <Card withBorder>
                <Stack gap="sm" align="flex-start">
                  <Title order={4}>
                    {attention.broken_links === 1 ? "1 broken link" : `${String(attention.broken_links)} broken links`}
                  </Title>
                  <Text>Notes point to something that does not exist.</Text>
                  <Anchor href={hrefFor({ section: "knowledge", page: "insights" })}>See them in Insights</Anchor>
                </Stack>
              </Card>
            )}
          </SimpleGrid>
        </>
      )}
    </Stack>
  );
};
