import { getOverview, listFlows } from "../../api";
import type { Flow } from "../../types";
import { useAutoReload } from "../../ui/useAutoReload";
import { useLoad } from "../../ui/useLoad";
import type { LoadState } from "../../ui/useLoad";

const REFRESH_MS = 10_000;

type Flows = {
  flows: LoadState<Flow[]>;
  nextRuns: Partial<Record<string, string | null>>;
  reloadError: string | null;
  refresh: () => void;
};

export const useFlows = (): Flows => {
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

  return {
    flows,
    nextRuns:
      overview.status === "ready"
        ? Object.fromEntries(overview.data.flows.map((flow) => [flow.name, flow.next_run]))
        : {},
    reloadError: flowsError ?? overviewError,
    refresh,
  };
};
