import type { EdgeKind, GraphNode, NodeKind } from "./types";

export const KIND_COLORS: Record<NodeKind, string> = {
  memory: "#4f6cf2",
  index: "#0891b2",
  rule: "#7c3aed",
  skill: "#16a34a",
  agent: "#db2777",
  "claude-md": "#475569",
  topic: "#ea580c",
  project: "#d1d5db",
};

export const BROKEN_COLOR = "#dc2626";
export const ORPHAN_COLOR = "#9ca3af";
export const PROMOTION_COLOR = "#f59e0b";

export const EDGE_COLORS: Record<EdgeKind, string> = {
  link: "#94a3b8",
  index: "#67e8f9",
  topic: "#fb923c",
  parent: "#7c2d12",
  project: "#e5e7eb",
};

export const EDGE_WEIGHTS: Record<EdgeKind, number> = {
  link: 1,
  index: 1,
  topic: 2,
  parent: 2,
  project: 0.05,
};

export const EDGE_SIZES: Record<EdgeKind, number> = {
  link: 1,
  index: 1,
  topic: 1,
  parent: 2,
  project: 0.5,
};

export const DIMMED_COLOR = "#e5e7eb";
export const PROJECT_NODE_SIZE = 3;

export const INFERRED_EDGE_COLOR = "#f472b6";

export type SizeBy = "links" | "uses";

export const SIZE_BY: readonly SizeBy[] = ["links", "uses"];

export const isSizeBy = (value: unknown): value is SizeBy =>
  SIZE_BY.some((option) => option === value);

export const nodeSize = (node: GraphNode, sizeBy: SizeBy): number => {
  if (node.kind === "topic") {
    return 6 + 3 * Math.sqrt(node.members ?? 0);
  }
  if (node.kind === "project") {
    return PROJECT_NODE_SIZE;
  }
  return 4 + 2 * Math.sqrt(sizeBy === "uses" ? node.uses : node.in_degree);
};

export const topicId = (slug: string): string => `topics/${slug}.md`;

export const nodeHref = (id: string): string =>
  `#/graph/${encodeURIComponent(id)}`;
