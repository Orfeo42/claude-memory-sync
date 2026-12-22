import { Anchor, Button, Card, Group, SimpleGrid, Stack, Text, ThemeIcon, Title } from "@mantine/core";
import { IconCircleCheck, IconInbox } from "@tabler/icons-react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { Attention, HeldFile } from "../types";
import { CodePath } from "../ui/CodePath";
import { EmptyState } from "../ui/EmptyState";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import { flowText } from "./flowNames";

type Props = {
  attention: Attention;
};

type MachineFiles = {
  machine: string;
  files: HeldFile[];
};

export const AttentionSection = ({ attention }: Props): JSX.Element => {
  const heldGroups: MachineFiles[] = [];
  for (const file of attention.held_files) {
    const last = heldGroups[heldGroups.length - 1];
    if (last?.machine === file.machine) {
      last.files.push(file);
    } else {
      heldGroups.push({ machine: file.machine, files: [file] });
    }
  }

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
            text="No proposals to review, no failed runs and nothing held back."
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
          <SimpleGrid cols={{ base: 1, md: 2 }} spacing="md">
            {attention.failed_runs.length > 0 && (
              <Card withBorder>
                <Stack gap="md">
                  <Title order={4}>Flows that failed last time</Title>
                  {attention.failed_runs.map((run) => (
                    <Stack key={run.id} gap={4} align="flex-start">
                      <Group gap="sm">
                        <Text fw={600}>{flowText(run.flow).title}</Text>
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
                        href={hrefFor({ section: "activity", id: run.id })}
                        aria-label={`Open the failed ${flowText(run.flow).title} run`}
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
                  {heldGroups.map((group) => (
                    <Stack key={group.machine} gap="xs" w="100%">
                      <Text fw={600}>{group.machine}</Text>
                      {group.files.map((file) => (
                        <Stack key={file.path} gap={2} align="flex-start">
                          <CodePath path={file.path} />
                          <Text c="dimmed">{file.reason}</Text>
                        </Stack>
                      ))}
                    </Stack>
                  ))}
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
