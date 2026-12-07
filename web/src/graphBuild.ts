import Graphology from "graphology";
import {
  BROKEN_COLOR,
  DIMMED_COLOR,
  EDGE_COLORS,
  EDGE_SIZES,
  INFERRED_EDGE_COLOR,
  KIND_COLORS,
  ORPHAN_COLOR,
  PROMOTION_COLOR,
  nodeSize,
  projectLabel,
  topicColor,
} from "./graphStyle";
import { layoutHierarchy } from "./graphLayout";
import type { SizeBy } from "./graphStyle";
import { isStringArray } from "./types";
import type { Graph, GraphNode } from "./types";

const nodeColor = (node: GraphNode): string => {
  if (node.kind === "topic") {
    return topicColor(node.depth);
  }
  if (node.kind === "project") {
    return KIND_COLORS.project;
  }
  if (node.broken_links > 0) {
    return BROKEN_COLOR;
  }
  if (node.orphan) {
    return ORPHAN_COLOR;
  }
  if (node.promotion_candidate) {
    return PROMOTION_COLOR;
  }
  return KIND_COLORS[node.kind];
};

const subtrees = (data: Graph): Map<string, string[]> => {
  const below = new Map<string, string[]>();
  data.edges.forEach((edge) => {
    if (edge.kind === "parent") {
      below.set(edge.target, [...(below.get(edge.target) ?? []), edge.source]);
    }
    if (edge.kind === "topic") {
      below.set(edge.source, [...(below.get(edge.source) ?? []), edge.target]);
    }
  });
  const result = new Map<string, string[]>();
  data.nodes.forEach((node) => {
    if (node.kind !== "topic") {
      return;
    }
    const seen = new Set<string>();
    const stack = [node.id];
    for (let id = stack.pop(); id !== undefined; id = stack.pop()) {
      if (!seen.has(id)) {
        seen.add(id);
        stack.push(...(below.get(id) ?? []));
      }
    }
    result.set(node.id, [...seen]);
  });
  return result;
};

export const buildGraph = (data: Graph, sizeBy: SizeBy): Graphology => {
  const graph = new Graphology({ type: "directed", multi: true });
  const positions = layoutHierarchy(data);
  const subtree = subtrees(data);
  data.nodes.forEach((node) => {
    graph.addNode(node.id, {
      label: node.kind === "project" ? projectLabel(node.name) : node.name,
      x: positions.get(node.id)?.x ?? 0,
      y: positions.get(node.id)?.y ?? 0,
      size: nodeSize(node, sizeBy),
      color: nodeColor(node),
      forceLabel: node.kind === "topic" || node.kind === "project",
      subtree: subtree.get(node.id) ?? [],
    });
  });
  data.edges.forEach((edge) => {
    if (!graph.hasNode(edge.source) || !graph.hasNode(edge.target)) {
      return;
    }
    graph.addEdge(edge.source, edge.target, {
      kind: edge.kind,
      size: EDGE_SIZES[edge.kind],
      color:
        edge.provenance === "inferred"
          ? INFERRED_EDGE_COLOR
          : EDGE_COLORS[edge.kind],
    });
  });
  return graph;
};

type ReducedNode = {
  color?: string;
  labelVisibility?: "visible" | "hidden";
};

export const SELECTED_ATTRIBUTE = "selected";

const inSubtree = (graph: Graphology, selected: string, id: string): boolean => {
  const subtree: unknown = graph.getNodeAttribute(selected, "subtree");
  return isStringArray(subtree) && subtree.includes(id);
};

export const reduceNode = (graph: Graphology, id: string, forceLabel: boolean): ReducedNode => {
  const selected: unknown = graph.getAttribute(SELECTED_ATTRIBUTE);
  const dimmed =
    typeof selected === "string" &&
    graph.hasNode(selected) &&
    id !== selected &&
    !graph.areNeighbors(selected, id) &&
    !inSubtree(graph, selected, id);
  if (dimmed) {
    return { color: DIMMED_COLOR, labelVisibility: "hidden" };
  }
  return forceLabel ? { labelVisibility: "visible" } : {};
};

type ReducedEdge = {
  visibility?: "hidden";
};

export const reduceEdge = (graph: Graphology, edgeId: string): ReducedEdge => {
  if (graph.getEdgeAttribute(edgeId, "kind") !== "project") {
    return {};
  }
  const selected: unknown = graph.getAttribute(SELECTED_ATTRIBUTE);
  const touchesSelection =
    typeof selected === "string" &&
    (graph.source(edgeId) === selected || graph.target(edgeId) === selected);
  return touchesSelection ? {} : { visibility: "hidden" };
};
