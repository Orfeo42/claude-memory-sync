import type { JSX } from "react";
import { GraphPage } from "../../GraphPage";

type Props = {
  id: string | null;
};

export const NetworkPage = ({ id }: Props): JSX.Element => (
  <div className="legacy">
    <GraphPage selectedId={id} />
  </div>
);
