import type { JSX } from "react";
import { ProposalsPage } from "../ProposalsPage";

type Props = {
  id: string | null;
};

export const InboxPage: (props: Props) => JSX.Element = () => (
  <div className="legacy">
    <ProposalsPage />
  </div>
);
