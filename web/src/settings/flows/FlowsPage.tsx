import type { JSX } from "react";
import { FlowList } from "./FlowList";
import { FlowView } from "./FlowView";

type Props = {
  flow: string | null;
};

export const FlowsPage = ({ flow }: Props): JSX.Element =>
  flow === null ? <FlowList /> : <FlowView key={flow} name={flow} />;
