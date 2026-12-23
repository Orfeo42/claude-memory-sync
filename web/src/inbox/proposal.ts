import type { ProposalRecord } from "../types";

export const POLL_MS = 3000;

export const displayName = (name: string): string => name.replace(/\.md$/, "");

export const isRunning = (proposal: ProposalRecord): boolean =>
  proposal.status === "approved" || proposal.status === "applying";
