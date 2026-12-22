import type { Proposal } from "../types";

export const POLL_MS = 3000;

export const displayName = (name: string): string => name.replace(/\.md$/, "");

export const isRunning = (proposal: Proposal): boolean =>
  proposal.status === "approved" || proposal.status === "applying";
