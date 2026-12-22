import { Anchor, Card, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { IconDeviceDesktop } from "@tabler/icons-react";
import type { JSX } from "react";
import { hrefFor } from "../route";
import type { OverviewMachine } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { RelativeTime } from "../ui/RelativeTime";

const CONFLICT_TEXTS: Readonly<Record<string, string>> = {
  local: "On conflict, this machine's pending edit wins",
  remote: "On conflict, the server's copy wins",
};

type Props = {
  machines: readonly OverviewMachine[];
};

export const MachinesSection = ({ machines }: Props): JSX.Element => (
  <Stack component="section" gap="md" aria-labelledby="machines-title">
    <Title order={3} id="machines-title">
      Machines
    </Title>
    {machines.length === 0 ? (
      <EmptyState
        icon={<IconDeviceDesktop />}
        title="No machines yet"
        text="Add a machine to start syncing."
        action={<Anchor href={hrefFor({ section: "settings", page: "machines" })}>Add a machine</Anchor>}
      />
    ) : (
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing="md">
        {machines.map((machine) => (
          <Card key={machine.name} withBorder component="article" aria-label={machine.name}>
            <Stack gap={4}>
              <Title order={4}>{machine.name}</Title>
              <Text>
                {machine.last_push === null ? (
                  "Never pushed"
                ) : (
                  <>
                    Last push <RelativeTime value={machine.last_push} />
                  </>
                )}
              </Text>
              <Text>{machine.active_token ? "Token active" : "No active token"}</Text>
              <Text fw={machine.held_files > 0 ? 600 : undefined}>
                {machine.held_files === 0 && "No held files"}
                {machine.held_files === 1 && "1 held file"}
                {machine.held_files > 1 && `${String(machine.held_files)} held files`}
              </Text>
              <Text c="dimmed">{CONFLICT_TEXTS[machine.conflict] ?? "Conflict setting not reported"}</Text>
            </Stack>
          </Card>
        ))}
      </SimpleGrid>
    )}
  </Stack>
);
