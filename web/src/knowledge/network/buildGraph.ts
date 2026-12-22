import Graphology from "graphology";
import type { EdgeKind, Graph, GraphNode } from "../../types";

export type SizeBy = "connections" | "uses";

export type NetworkNode = {
  node: GraphNode;
  label: string;
  x: number;
  y: number;
  size: number;
  shape: "circle" | "diamond";
};

export type NetworkEdge = {
  kind: EdgeKind;
  weight: number;
};

export type NetworkGraph = Graphology<NetworkNode, NetworkEdge>;

export type Network = {
  graph: NetworkGraph;
  isolated: NetworkNode[];
};

export const EDGE_WEIGHTS: Record<EdgeKind, number> = {
  link: 4,
  related: 3,
  parent: 2,
  topic: 1,
  project: 1,
};

const SEED_RADIUS = 1000;
const HASH_OFFSET = 2166136261;
const HASH_PRIME = 16777619;
const HASH_RANGE = 4294967296;
const ISOLATED_SPACING = 40;
const ISOLATED_PER_ROW = 40;

const FILE_SIZE = { base: 3, scale: 1.1, max: 10 };
const TOPIC_SIZE = { base: 6, scale: 1.5, max: 16 };

export const hashUnit = (text: string): number => {
  let hash = HASH_OFFSET;
  for (let index = 0; index < text.length; index += 1) {
    hash = Math.imul(hash ^ text.charCodeAt(index), HASH_PRIME);
  }
  return (hash >>> 0) / HASH_RANGE;
};

export const nodeSize = (node: GraphNode, sizeBy: SizeBy): number => {
  const scale = node.kind === "topic" ? TOPIC_SIZE : FILE_SIZE;
  const amount = sizeBy === "uses" ? node.uses : node.connections;
  return Math.min(scale.base + scale.scale * Math.sqrt(amount), scale.max);
};

const toNetworkNode = (node: GraphNode): NetworkNode => {
  const angle = 2 * Math.PI * hashUnit(node.id);
  const radius = SEED_RADIUS * Math.sqrt(hashUnit(`${node.id}#radius`));
  return {
    node,
    label: node.name,
    x: radius * Math.cos(angle),
    y: radius * Math.sin(angle),
    size: nodeSize(node, "connections"),
    shape: node.kind === "topic" ? "diamond" : "circle",
  };
};

export const buildNetwork = (data: Graph): Network => {
  const graph: NetworkGraph = new Graphology<NetworkNode, NetworkEdge>({ type: "directed", multi: true });
  const known = new Set(data.nodes.map((node) => node.id));
  const edges = data.edges.filter((edge) => known.has(edge.source) && known.has(edge.target));
  const connected = new Set(edges.flatMap((edge) => [edge.source, edge.target]));
  const isolated: NetworkNode[] = [];
  data.nodes.forEach((node) => {
    if (connected.has(node.id)) {
      graph.addNode(node.id, toNetworkNode(node));
    } else {
      isolated.push(toNetworkNode(node));
    }
  });
  edges.forEach((edge) => {
    graph.addEdge(edge.source, edge.target, { kind: edge.kind, weight: EDGE_WEIGHTS[edge.kind] });
  });
  return { graph, isolated };
};

export const addIsolated = (graph: NetworkGraph, isolated: readonly NetworkNode[]): void => {
  if (isolated.length === 0) {
    return;
  }
  const placed = graph.mapNodes((_id, attributes) => attributes);
  const left = placed.length === 0 ? 0 : Math.min(...placed.map((item) => item.x));
  const right = placed.length === 0 ? 0 : Math.max(...placed.map((item) => item.x));
  const bottom = placed.length === 0 ? 0 : Math.min(...placed.map((item) => item.y));
  const spacing = Math.max(ISOLATED_SPACING, (right - left) / ISOLATED_PER_ROW);
  const columns = Math.min(isolated.length, ISOLATED_PER_ROW);
  const start = (left + right) / 2 - ((columns - 1) * spacing) / 2;
  const ordered = [...isolated].sort(
    (a, b) => a.node.project.localeCompare(b.node.project) || a.node.id.localeCompare(b.node.id),
  );
  ordered.forEach((item, index) => {
    graph.addNode(item.node.id, {
      ...item,
      x: start + (index % columns) * spacing,
      y: bottom - (Math.floor(index / columns) + 2) * spacing,
    });
  });
};
