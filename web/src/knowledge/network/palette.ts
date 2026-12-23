import type { GraphNode, NodeKind } from "../../types";
import { projectLabel } from "../../ui/names";
import { KIND_LABELS } from "./labels";

export type ColorBy = "project" | "kind";

export type ColorName =
  "indigo" | "teal" | "grape" | "green" | "pink" | "cyan" | "lime" | "red" | "orange" | "gray";

export const COLOR_NAMES: readonly ColorName[] = [
  "indigo",
  "teal",
  "grape",
  "green",
  "pink",
  "cyan",
  "lime",
  "red",
  "orange",
  "gray",
];

const PROJECT_COLORS: readonly ColorName[] = ["indigo", "teal", "grape", "green", "pink", "cyan", "lime"];

const KIND_COLORS: Record<NodeKind, ColorName> = {
  memory: "indigo",
  rule: "grape",
  skill: "green",
  agent: "pink",
  instructions: "red",
  topic: "orange",
  project: "gray",
};

export const TOPIC_KEY = "topic";
export const OTHER_KEY = "other";
const PROJECT_KEY_PREFIX = "project:";

export const rankProjects = (nodes: readonly GraphNode[]): string[] => {
  const counts = new Map<string, number>();
  nodes
    .filter((node) => node.kind !== "topic")
    .forEach((node) => counts.set(node.project, (counts.get(node.project) ?? 0) + 1));
  return [...counts]
    .sort(([nameA, a], [nameB, b]) => b - a || nameA.localeCompare(nameB))
    .slice(0, PROJECT_COLORS.length)
    .map(([name]) => name);
};

export const colorKey = (node: GraphNode, colorBy: ColorBy, ranked: readonly string[]): string => {
  if (node.kind === "topic") {
    return TOPIC_KEY;
  }
  if (colorBy === "kind") {
    return node.kind;
  }
  return ranked.includes(node.project) ? `${PROJECT_KEY_PREFIX}${node.project}` : OTHER_KEY;
};

export const colorName = (node: GraphNode, colorBy: ColorBy, ranked: readonly string[]): ColorName => {
  if (node.kind === "topic" || colorBy === "kind") {
    return KIND_COLORS[node.kind];
  }
  return PROJECT_COLORS[ranked.indexOf(node.project)] ?? "gray";
};

export type LegendEntry = {
  key: string;
  label: string;
  color: ColorName;
  isTopic: boolean;
};

const legendLabel = (node: GraphNode, key: string, colorBy: ColorBy): string => {
  if (key === OTHER_KEY) {
    return "Other projects";
  }
  if (node.kind === "topic" || colorBy === "kind") {
    return KIND_LABELS[node.kind];
  }
  return projectLabel(node.project);
};

export const legendEntries = (
  nodes: readonly GraphNode[],
  colorBy: ColorBy,
  ranked: readonly string[],
): LegendEntry[] => {
  const entries = new Map<string, LegendEntry>();
  nodes.forEach((node) => {
    const key = colorKey(node, colorBy, ranked);
    if (!entries.has(key)) {
      entries.set(key, {
        key,
        label: legendLabel(node, key, colorBy),
        color: colorName(node, colorBy, ranked),
        isTopic: node.kind === "topic",
      });
    }
  });
  const order = (entry: LegendEntry): number => {
    if (entry.isTopic) {
      return 0;
    }
    if (entry.key === OTHER_KEY) {
      return ranked.length + 2;
    }
    const rank = ranked.indexOf(entry.key.slice(PROJECT_KEY_PREFIX.length));
    return rank < 0 ? ranked.length + 1 : rank + 1;
  };
  return [...entries.values()].sort((a, b) => order(a) - order(b) || a.label.localeCompare(b.label));
};
