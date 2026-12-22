import type { JSX } from "react";
import { ChangesPage } from "../ChangesPage";
import { RunsPage } from "../RunsPage";

type Props = {
  id: string | null;
};

export const ActivityPage = ({ id }: Props): JSX.Element => (
  <div className="legacy">
    <RunsPage id={id} />
    {id === null && <ChangesPage />}
  </div>
);
