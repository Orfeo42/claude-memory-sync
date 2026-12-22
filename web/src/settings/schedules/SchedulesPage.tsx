import { SimpleGrid } from "@mantine/core";
import { IconCalendarTime } from "@tabler/icons-react";
import type { JSX } from "react";
import { getOverview, listFlows } from "../../api";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useAutoReload } from "../../ui/useAutoReload";
import { useLoad } from "../../ui/useLoad";
import { FlowCard } from "./FlowCard";

const REFRESH_MS = 10_000;

export const SchedulesPage = (): JSX.Element => {
  const flows = useLoad(listFlows, []);
  const overview = useLoad(getOverview, []);
  const reloadFlows = flows.status === "ready" ? flows.reload : undefined;
  const reloadOverview = overview.status === "ready" ? overview.reload : undefined;
  const reloading =
    (flows.status === "ready" && flows.reloading) ||
    (overview.status === "ready" && overview.reloading);
  const flowsError = flows.status === "ready" ? flows.reloadError : null;
  const overviewError = overview.status === "ready" ? overview.reloadError : null;

  const refresh = (): void => {
    reloadFlows?.();
    reloadOverview?.();
  };

  useAutoReload(flows.status === "ready" && !reloading ? refresh : null, REFRESH_MS);

  return (
    <>
      <PageHeader
        title="Schedules"
        description="When the server does its work. Schedule times are in the server's time zone."
      />
      <ReloadAlert error={flowsError ?? overviewError} onRetry={refresh} />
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
              nextRun={
                overview.status === "ready"
                  ? overview.data.flows.find((item) => item.name === flow.name)?.next_run
                  : undefined
              }
              onChanged={refresh}
            />
          ))}
        </SimpleGrid>
      ) : null}
    </>
  );
};
