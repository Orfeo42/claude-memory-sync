import Graphology from "graphology";
import forceAtlas2 from "graphology-layout-forceatlas2";
import {
  BROKEN_COLOR,
  DIMMED_COLOR,
  EDGE_COLORS,
  EDGE_SIZES,
  EDGE_WEIGHTS,
  INFERRED_EDGE_COLOR,
  KIND_COLORS,
  ORPHAN_COLOR,
  PROMOTION_COLOR,
  nodeSize,
} from "./graphStyle";
import type { SizeBy } from "./graphStyle";
import type { Graph, GraphNode } from "./types";

const LAYOUT_ITERATIONS = 200;

const nodeColor = (node: GraphNode): string => {
  if (node.kind === "topic" || node.kind === "project") {
    return KIND_COLORS[node.kind];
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

export const buildGraph = (data: Graph, sizeBy: SizeBy): Graphology => {
  const graph = new Graphology({ type: "directed", multi: true });
  const count = data.nodes.length;
  data.nodes.forEach((node, index) => {
    const angle = (2 * Math.PI * index) / Math.max(count, 1);
    graph.addNode(node.id, {
      label: node.name,
      x: Math.cos(angle),
      y: Math.sin(angle),
      size: nodeSize(node, sizeBy),
      color: nodeColor(node),
      forceLabel: node.kind === "topic",
    });
  });
  data.edges.forEach((edge) => {
    if (!graph.hasNode(edge.source) || !graph.hasNode(edge.target)) {
      return;
    }
    graph.addEdge(edge.source, edge.target, {
      size: EDGE_SIZES[edge.kind],
      weight: EDGE_WEIGHTS[edge.kind],
      color:
        edge.provenance === "inferred"
          ? INFERRED_EDGE_COLOR
          : EDGE_COLORS[edge.kind],
    });
  });
  if (count > 1) {
    forceAtlas2.assign(graph, {
      iterations: LAYOUT_ITERATIONS,
      settings: { ...forceAtlas2.inferSettings(graph), edgeWeightInfluence: 1 },
    });
  }
  return graph;
};

type ReducedNode = {
  color?: string;
  labelVisibility?: "visible" | "hidden";
};

export const SELECTED_ATTRIBUTE = "selected";

export const reduceNode = (graph: Graphology, id: string, forceLabel: boolean): ReducedNode => {
  const selected: unknown = graph.getAttribute(SELECTED_ATTRIBUTE);
  const dimmed =
    typeof selected === "string" &&
    graph.hasNode(selected) &&
    id !== selected &&
    !graph.areNeighbors(selected, id);
  if (dimmed) {
    return { color: DIMMED_COLOR, labelVisibility: "hidden" };
  }
  return forceLabel ? { labelVisibility: "visible" } : {};
};
