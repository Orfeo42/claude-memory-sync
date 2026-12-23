import { Stack, Title } from "@mantine/core";
import { IconHelpCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import { getFlowChart } from "../../api";
import { hrefFor } from "../../route";
import { BackLink } from "../../ui/BackLink";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { flowDescription, flowName } from "../../ui/names";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { FlowCard } from "./FlowCard";
import { FlowChart } from "./FlowChart";
import { useFlows } from "./useFlows";

type Props = {
  name: string;
};

export const FlowView = ({ name }: Props): JSX.Element => {
  const { flows, nextRuns, reloadError, refresh } = useFlows();
  const chart = useLoad((signal) => getFlowChart(name, signal), [name]);
  const flow = flows.status === "ready" ? flows.data.find((item) => item.name === name) : undefined;
  const unknown = flows.status === "ready" && flow === undefined;

  return (
    <Stack gap="lg" align="stretch">
      <BackLink
        href={hrefFor({ section: "settings", page: "flows", flow: null })}
        label="Back to flows"
      />
      {unknown ? (
        <EmptyState
          icon={<IconHelpCircle />}
          title="Unknown flow"
          text={`The server has no flow named "${name}".`}
        />
      ) : (
        <>
          <PageHeader title={flowName(name)} description={flowDescription(name)} />
          <ReloadAlert error={reloadError} onRetry={refresh} />
          {flows.status === "loading" ? <Loading /> : null}
          {flows.status === "error" ? (
            <ErrorState message={flows.message} onRetry={flows.retry} />
          ) : null}
          {flow === undefined ? null : (
            <FlowCard
              flow={flow}
              nextRun={nextRuns[flow.name]}
              variant="page"
              onChanged={refresh}
            />
          )}
          <Title order={3}>What it does</Title>
          {chart.status === "loading" ? <Loading /> : null}
          {chart.status === "error" ? (
            <ErrorState message={chart.message} onRetry={chart.retry} />
          ) : null}
          {chart.status === "ready" ? <FlowChart chart={chart.data} /> : null}
        </>
      )}
    </Stack>
  );
};
