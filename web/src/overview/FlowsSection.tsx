import { SimpleGrid, Stack, Title } from "@mantine/core";
import { IconPlayerPlay } from "@tabler/icons-react";
import type { JSX } from "react";
import type { OverviewFlow } from "../types";
import { EmptyState } from "../ui/EmptyState";
import { FlowCard } from "./FlowCard";

type Props = {
  flows: readonly OverviewFlow[];
  onRan: () => void;
};

export const FlowsSection = ({ flows, onRan }: Props): JSX.Element => (
  <Stack component="section" gap="md" aria-labelledby="flows-title">
    <Title order={3} id="flows-title">
      Flows
    </Title>
    {flows.length === 0 ? (
      <EmptyState icon={<IconPlayerPlay />} title="No flows" text="The server reports no flows." />
    ) : (
      <SimpleGrid cols={{ base: 1, md: 3 }} spacing="md">
        {flows.map((flow) => (
          <FlowCard key={flow.name} flow={flow} onRan={onRan} />
        ))}
      </SimpleGrid>
    )}
  </Stack>
);
