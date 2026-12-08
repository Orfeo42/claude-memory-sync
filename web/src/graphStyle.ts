import type { EdgeKind, GraphNode, NodeKind } from "./types";

export const KIND_COLORS: Record<NodeKind, string> = {
  memory: "#4f6cf2",
  index: "#0891b2",
  rule: "#7c3aed",
  skill: "#16a34a",
  agent: "#db2777",
  "claude-md": "#475569",
  topic: "#ea580c",
  project: "#94a3b8",
};

export const BROKEN_COLOR = "#dc2626";
export const ORPHAN_COLOR = "#9ca3af";
export const PROMOTION_COLOR = "#f59e0b";

export const EDGE_COLORS: Record<EdgeKind, string> = {
  link: "#eef2f7",
  index: "#67e8f9",
  topic: "#fed7aa",
  parent: "#7c2d12",
  project: "#cbd5e1",
  related: "#0d9488",
};

export const EDGE_SIZES: Record<EdgeKind, number> = {
  link: 1,
  index: 1,
  topic: 1,
  parent: 2,
  project: 1,
  related: 1,
};

export const TOPIC_DEPTH_COLORS: readonly string[] = ["#7c2d12", "#ea580c", "#fb923c"];

export const topicColor = (depth: number): string =>
  TOPIC_DEPTH_COLORS[Math.min(Math.max(depth, 0), TOPIC_DEPTH_COLORS.length - 1)] ?? KIND_COLORS.topic;

export const DIMMED_COLOR = "#e5e7eb";
export const PROJECT_NODE_SIZE = 5;

export const INFERRED_EDGE_COLOR = "#f472b6";

export type SizeBy = "links" | "uses";

export const SIZE_BY: readonly SizeBy[] = ["links", "uses"];

export const isSizeBy = (value: unknown): value is SizeBy =>
  SIZE_BY.some((option) => option === value);

export const nodeSize = (node: GraphNode, sizeBy: SizeBy): number => {
  if (node.kind === "topic") {
    return 6 + 3 * Math.sqrt(node.total);
  }
  if (node.kind === "project") {
    return PROJECT_NODE_SIZE;
  }
  return 4 + 2 * Math.sqrt(sizeBy === "uses" ? node.uses : node.in_degree);
};

export const topicId = (slug: string): string => `topics/${slug}.md`;

const TOPIC_ID = /^topics\/(.+)\.md$/;

export const topicSlug = (id: string): string | null =>
  TOPIC_ID.exec(id)?.[1] ?? null;

export const knowledgeHref = (id: string): string =>
  `#/knowledge/${encodeURIComponent(id)}`;

export const nodeHref = (id: string): string =>
  `#/graph/${encodeURIComponent(id)}`;

const HOME_PREFIX = "HOME-";

export const projectLabel = (name: string): string =>
  name.startsWith(HOME_PREFIX) ? name.slice(HOME_PREFIX.length) : name;
