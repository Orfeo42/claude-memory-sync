import { Anchor, Box, Card, Group, Stack, Text, Title } from "@mantine/core";
import { IconHistory } from "@tabler/icons-react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { Change } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";

type Props = {
  changes: readonly Change[];
};

export const LatestChangesSection = ({ changes }: Props): JSX.Element => (
  <Stack component="section" gap="md" aria-labelledby="changes-title">
    <Title order={3} id="changes-title">
      Latest changes
    </Title>
    {changes.length === 0 ? (
      <EmptyState icon={<IconHistory />} title="No changes yet" text="Changes made by the flows show up here." />
    ) : (
      <Card withBorder>
        <Stack gap="md" component="ul" m={0} p={0} style={{ listStyle: "none" }}>
          {changes.map((change) => (
            <Group key={change.id} component="li" justify="space-between" gap="xs">
              <Group gap="sm" wrap="nowrap" align="flex-start">
                <Box flex="0 0 auto">
                  <StatusBadge status={change.kind} />
                </Box>
                {typeof change.undone_at === "string" && (
                  <Box flex="0 0 auto">
                    <StatusBadge status="undone" />
                  </Box>
                )}
                <Text
                  c={typeof change.undone_at === "string" ? "dimmed" : undefined}
                  style={{ overflowWrap: "anywhere" }}
                >
                  {change.summary}
                </Text>
              </Group>
              <Group gap="md">
                <Text c="dimmed">
                  <RelativeTime value={change.created_at} />
                </Text>
                {typeof change.undone_at === "string" && (
                  <Text c="dimmed">
                    Undone <RelativeTime value={change.undone_at} />
                  </Text>
                )}
                <Anchor
                  href={hrefFor({ section: "activity", view: "runs", id: change.run_id })}
                  aria-label={`Open run: ${change.summary}`}
                >
                  Open run
                </Anchor>
              </Group>
            </Group>
          ))}
        </Stack>
      </Card>
    )}
  </Stack>
);
