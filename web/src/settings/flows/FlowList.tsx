import { SimpleGrid } from "@mantine/core";
import { IconCalendarTime } from "@tabler/icons-react";
import type { JSX } from "react";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { ChatPrompts } from "./ChatPrompts";
import { FlowCard } from "./FlowCard";
import { useFlows } from "./useFlows";

export const FlowList = (): JSX.Element => {
  const { flows, nextRuns, reloadError, refresh } = useFlows();

  return (
    <>
      <PageHeader
        title="Flows"
        description="What the server does by itself. Schedule times are in the server's time zone."
      />
      <ReloadAlert error={reloadError} onRetry={refresh} />
      {flows.status === "loading" ? <Loading /> : null}
      {flows.status === "error" ? (
        <ErrorState message={flows.message} onRetry={flows.retry} />
      ) : null}
      {flows.status === "ready" && flows.data.length === 0 ? (
        <EmptyState
          icon={<IconCalendarTime />}
          title="No flows"
          text="The server reports no scheduled work."
        />
      ) : null}
      {flows.status === "ready" ? (
        <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing="lg">
          {flows.data.map((flow) => (
            <FlowCard
              key={flow.name}
              flow={flow}
              nextRun={nextRuns[flow.name]}
              variant="list"
              onChanged={refresh}
            />
          ))}
        </SimpleGrid>
      ) : null}
      <ChatPrompts />
    </>
  );
};
