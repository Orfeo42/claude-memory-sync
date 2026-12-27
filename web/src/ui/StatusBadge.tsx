import { Badge } from "@mantine/core";
import type { JSX } from "react";
import type { ChangeKind, ProposalStatus, RunStatus, StepStatus } from "../types";

export type Status = RunStatus | StepStatus | ProposalStatus | ChangeKind | "undone";

const COLORS: Record<Status, string> = {
  running: "blue",
  succeeded: "green",
  failed: "red",
  partial: "yellow",
  interrupted: "orange",
  skipped: "gray",
  lossy: "yellow",
  pending: "yellow",
  approved: "teal",
  applying: "blue",
  applied: "green",
  rejected: "red",
  expired: "gray",
  merged: "indigo",
  moved: "indigo",
  lifted: "violet",
  archived: "gray",
  rewritten: "indigo",
  topics: "teal",
  facts: "teal",
  learned: "green",
  undone: "orange",
};

type Props = {
  status: Status;
};

export const StatusBadge = ({ status }: Props): JSX.Element => (
  <Badge variant="dot" color={COLORS[status]}>
    {status}
  </Badge>
);
