import type { JSX } from "react";
import { SyncMachinesTable } from "../../SyncMachines";

export const MachinesPage = (): JSX.Element => (
  <div className="legacy">
    <SyncMachinesTable reloadKey={0} />
  </div>
);
