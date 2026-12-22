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

export type Filter = (typeof FILTERS)[number]["value"];
