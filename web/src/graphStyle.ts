import type { EdgeKind, GraphNode, NodeKind } from "./types";

export const KIND_COLORS: Record<NodeKind, string> = {
  memory: "#4f6cf2",
  index: "#0891b2",
  rule: "#7c3aed",
  skill: "#16a34a",
  agent: "#db2777",
  "claude-md": "#475569",
};

export const BROKEN_COLOR = "#dc2626";
export const ORPHAN_COLOR = "#9ca3af";
export const PROMOTION_COLOR = "#f59e0b";

export const EDGE_COLORS: Record<EdgeKind, string> = {
  link: "#94a3b8",
  index: "#67e8f9",
};

export const INFERRED_EDGE_COLOR = "#f472b6";

export type SizeBy = "links" | "uses";

export const SIZE_BY: readonly SizeBy[] = ["links", "uses"];

export const isSizeBy = (value: unknown): value is SizeBy =>
  SIZE_BY.some((option) => option === value);

export const nodeSize = (node: GraphNode, sizeBy: SizeBy): number =>
  4 + 2 * Math.sqrt(sizeBy === "uses" ? node.uses : node.in_degree);

export const nodeHref = (id: string): string =>
  `#/graph/${encodeURIComponent(id)}`;
