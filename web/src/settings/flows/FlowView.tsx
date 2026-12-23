import { Anchor, Stack, Title } from "@mantine/core";
import { IconArrowLeft, IconHelpCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import { getFlowChart } from "../../api";
import { hrefFor } from "../../route";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { flowName } from "../../ui/names";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { FlowCard } from "./FlowCard";
import { FlowChart } from "./FlowChart";
import { useFlows } from "./useFlows";

const BACK_ICON_SIZE = 20;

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
      <Anchor href={hrefFor({ section: "settings", page: "flows", flow: null })} w="fit-content">
        <IconArrowLeft size={BACK_ICON_SIZE} aria-hidden /> Back to flows
      </Anchor>
      {unknown ? (
        <EmptyState
          icon={<IconHelpCircle />}
          title="Unknown flow"
          text={`The server has no flow named "${name}".`}
        />
      ) : (
        <>
          <PageHeader title={flowName(name)} />
          <ReloadAlert error={reloadError} onRetry={refresh} />
          {flows.status === "loading" ? <Loading /> : null}
          {flows.status === "error" ? (
            <ErrorState message={flows.message} onRetry={flows.retry} />
          ) : null}
          {flow === undefined ? null : (
            <FlowCard flow={flow} nextRun={nextRuns[flow.name]} onChanged={refresh} />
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
