import type { SuggestionStatus } from "../types";

export const FILTERS = [
  { value: "open", label: "Open" },
  { value: "pending", label: "Pending" },
  { value: "failed", label: "Failed" },
  { value: "approved", label: "Approved" },
  { value: "applying", label: "Applying" },
  { value: "applied", label: "Applied" },
  { value: "rejected", label: "Rejected" },
  { value: "expired", label: "Expired" },
] as const;

export const SUGGESTION_STATUSES: Partial<Record<Filter, SuggestionStatus>> = {
  open: "pending",
  pending: "pending",
  approved: "approved",
  rejected: "rejected",
};

export type Filter = (typeof FILTERS)[number]["value"];
