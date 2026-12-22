import { Alert, Button, Group, Stack, Text } from "@mantine/core";
import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getOverview } from "../api";
import type { Overview } from "../types";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { PageHeader } from "../ui/PageHeader";
import { useLoad } from "../ui/useLoad";
import { AttentionSection } from "./AttentionSection";
import { FlowsSection } from "./FlowsSection";
import { LatestChangesSection } from "./LatestChangesSection";
import { MachinesSection } from "./MachinesSection";
import { StoreSection } from "./StoreSection";

const REFRESH_MS = 60_000;

type Snapshot = {
  overview: Overview;
  refreshError: string | null;
};

export const OverviewPage = (): JSX.Element => {
  const [last, setLast] = useState<Overview | null>(null);
  const state = useLoad(async (signal): Promise<Snapshot> => {
    try {
      const overview = await getOverview(signal);
      setLast(overview);
      return { overview, refreshError: null };
    } catch (error: unknown) {
      if (last === null) {
        throw error;
      }
      return { overview: last, refreshError: errorMessage(error) };
    }
  }, []);
  const reload = state.status === "ready" ? state.reload : null;

  useEffect(() => {
    if (reload === null) {
      return undefined;
    }
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") {
        reload();
      }
    }, REFRESH_MS);
    return () => {
      window.clearInterval(timer);
    };
  }, [reload]);

  return (
    <>
      <PageHeader title="Overview" />
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <Stack gap="xl">
          {state.data.refreshError !== null && (
            <Alert color="yellow" title="Could not refresh, showing older data">
              <Group justify="space-between" gap="sm">
                <Text>{state.data.refreshError}</Text>
                <Button variant="default" onClick={state.reload}>
                  Retry
                </Button>
              </Group>
            </Alert>
          )}
          <AttentionSection attention={state.data.overview.attention} />
          <FlowsSection flows={state.data.overview.flows} onRan={state.reload} />
          <MachinesSection machines={state.data.overview.machines} />
          <StoreSection store={state.data.overview.store} />
          <LatestChangesSection changes={state.data.overview.latest_changes} />
        </Stack>
      )}
    </>
  );
};
