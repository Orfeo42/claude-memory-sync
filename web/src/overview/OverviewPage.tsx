import { Stack } from "@mantine/core";
import type { JSX } from "react";
import { getOverview } from "../api";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { PageHeader } from "../ui/PageHeader";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import { AttentionSection } from "./AttentionSection";
import { FlowsSection } from "./FlowsSection";
import { HabitsSection } from "./HabitsSection";
import { LatestChangesSection } from "./LatestChangesSection";
import { MachinesSection } from "./MachinesSection";
import { StoreSection } from "./StoreSection";

const REFRESH_MS = 60_000;

export const OverviewPage = (): JSX.Element => {
  const state = useLoad(getOverview, []);
  useAutoReload(state.status === "ready" && !state.reloading ? state.reload : null, REFRESH_MS);

  return (
    <>
      <PageHeader title="Overview" />
      {state.status === "loading" && <Loading />}
      {state.status === "error" && <ErrorState message={state.message} onRetry={state.retry} />}
      {state.status === "ready" && (
        <>
          <ReloadAlert error={state.reloadError} onRetry={state.reload} />
          <Stack gap="xl">
            <AttentionSection attention={state.data.attention} />
            <HabitsSection pageLoadedAt={state.data.generated_at} />
            <FlowsSection flows={state.data.flows} onRan={state.reload} />
            <MachinesSection machines={state.data.machines} />
            <StoreSection store={state.data.store} />
            <LatestChangesSection changes={state.data.latest_changes} />
          </Stack>
        </>
      )}
    </>
  );
};
