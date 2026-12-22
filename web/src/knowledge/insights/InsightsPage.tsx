import type { JSX } from "react";
import { GraphReport } from "../../GraphReport";
import { hrefFor } from "../../route";

const openNode = (id: string): void => {
  window.location.hash = hrefFor({ section: "knowledge", page: "network", id });
};

export const InsightsPage = (): JSX.Element => (
  <div className="legacy">
    <GraphReport onSelect={openNode} />
  </div>
);
