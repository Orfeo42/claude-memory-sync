import { topicId } from "./graphStyle";
import type { Graph, GraphNode } from "./types";

export type Point = { x: number; y: number };

type Span = { start: number; end: number };

type Forest = {
  roots: GraphNode[];
  children: Map<string, GraphNode[]>;
};

export const ENTRY_OFFSET = 0.6;
export const ROW_SPACING = 0.25;
export const ROW_CAPACITY = 12;

const FULL_CIRCLE = 2 * Math.PI;

const compareText = (a: string, b: string): number => {
  if (a < b) {
    return -1;
  }
  return a > b ? 1 : 0;
};

const compareWeight = (a: GraphNode, b: GraphNode): number =>
  b.total - a.total || compareText(a.id, b.id);

const polar = (radius: number, angle: number): Point => ({
  x: radius * Math.cos(angle),
  y: radius * Math.sin(angle),
});

const markReachable = (start: GraphNode, children: Map<string, GraphNode[]>, visited: Set<string>): void => {
  const stack = [start];
  for (let node = stack.pop(); node !== undefined; node = stack.pop()) {
    if (visited.has(node.id)) {
      continue;
    }
    visited.add(node.id);
    stack.push(...(children.get(node.id) ?? []));
  }
};

const buildForest = (topics: GraphNode[]): Forest => {
  const byId = new Map(topics.map((topic) => [topic.id, topic]));
  const children = new Map<string, GraphNode[]>();
  const roots: GraphNode[] = [];
  topics.forEach((topic) => {
    const parentId = topic.parent === undefined || topic.parent === "" ? "" : topicId(topic.parent);
    if (parentId === topic.id || !byId.has(parentId)) {
      roots.push(topic);
      return;
    }
    children.set(parentId, [...(children.get(parentId) ?? []), topic]);
  });
  const visited = new Set<string>();
  roots.forEach((root) => {
    markReachable(root, children, visited);
  });
  [...topics].sort((a, b) => compareText(a.id, b.id)).forEach((topic) => {
    if (visited.has(topic.id)) {
      return;
    }
    roots.push(topic);
    markReachable(topic, children, visited);
  });
  return { roots, children };
};

type SpanContext = {
  children: Map<string, GraphNode[]>;
  assigned: Set<string>;
  spans: Map<string, Span>;
};

const assignSpans = (nodes: GraphNode[], span: Span, context: SpanContext): void => {
  const ordered = [...nodes].sort(compareWeight);
  ordered.forEach((node) => context.assigned.add(node.id));
  const weight = ordered.reduce((sum, node) => sum + node.total + 1, 0);
  let start = span.start;
  ordered.forEach((node) => {
    const end = start + ((node.total + 1) / weight) * (span.end - span.start);
    const own = { start, end };
    context.spans.set(node.id, own);
    start = end;
    const kids = (context.children.get(node.id) ?? []).filter((kid) => !context.assigned.has(kid.id));
    assignSpans(kids, own, context);
  });
};

const placeTopics = (topics: GraphNode[], positions: Map<string, Point>): Map<string, Span> => {
  const forest = buildForest(topics);
  const spans = new Map<string, Span>();
  assignSpans(forest.roots, { start: 0, end: FULL_CIRCLE }, { children: forest.children, assigned: new Set(), spans });
  const shift = forest.roots.length === 1 ? 1 : 0;
  topics.forEach((topic) => {
    const span = spans.get(topic.id);
    if (span === undefined) {
      return;
    }
    positions.set(topic.id, polar(Math.max(0, topic.depth + 1 - shift), (span.start + span.end) / 2));
  });
  return spans;
};

const deepestTopic = (entry: GraphNode, topicsById: Map<string, GraphNode>): GraphNode | undefined => {
  const candidates = entry.topics.flatMap((slug) => topicsById.get(topicId(slug)) ?? []);
  return candidates.reduce<GraphNode | undefined>((best, topic) => {
    if (best === undefined || topic.depth > best.depth) {
      return topic;
    }
    return topic.depth === best.depth && topic.id < best.id ? topic : best;
  }, undefined);
};

const fanEntries = (
  entries: GraphNode[],
  topicRadius: number,
  span: Span,
  positions: Map<string, Point>,
): void => {
  entries.forEach((entry, index) => {
    const row = Math.floor(index / ROW_CAPACITY);
    const inRow = Math.min(ROW_CAPACITY, entries.length - row * ROW_CAPACITY);
    const slot = index % ROW_CAPACITY;
    const angle = span.start + ((span.end - span.start) * (slot + 0.5)) / inRow;
    positions.set(entry.id, polar(topicRadius + ENTRY_OFFSET + ROW_SPACING * row, angle));
  });
};

const placeEntries = (
  nodes: GraphNode[],
  topicsById: Map<string, GraphNode>,
  spans: Map<string, Span>,
  positions: Map<string, Point>,
): void => {
  const groups = new Map<string, GraphNode[]>();
  nodes
    .filter((node) => node.kind === "memory")
    .sort((a, b) => compareText(a.id, b.id))
    .forEach((entry) => {
      const anchor = deepestTopic(entry, topicsById);
      if (anchor !== undefined) {
        groups.set(anchor.id, [...(groups.get(anchor.id) ?? []), entry]);
      }
    });
  groups.forEach((entries, anchorId) => {
    const span = spans.get(anchorId);
    const point = positions.get(anchorId);
    if (span === undefined || point === undefined) {
      return;
    }
    fanEntries(entries, Math.hypot(point.x, point.y), span, positions);
  });
};

const maxRadius = (positions: Map<string, Point>): number =>
  Math.max(0, ...[...positions.values()].map((point) => Math.hypot(point.x, point.y)));

const placeRing = (nodes: GraphNode[], radius: number, positions: Map<string, Point>): void => {
  nodes.forEach((node, index) => {
    positions.set(node.id, polar(radius, (FULL_CIRCLE * index) / nodes.length));
  });
};

const compareKindThenId = (a: GraphNode, b: GraphNode): number =>
  compareText(a.kind, b.kind) || compareText(a.id, b.id);

export const layoutHierarchy = (data: Graph): Map<string, Point> => {
  const positions = new Map<string, Point>();
  const topics = data.nodes.filter((node) => node.kind === "topic");
  const topicsById = new Map(topics.map((topic) => [topic.id, topic]));
  const spans = placeTopics(topics, positions);
  placeEntries(data.nodes, topicsById, spans, positions);
  const outer = data.nodes
    .filter((node) => node.kind !== "project" && !positions.has(node.id))
    .sort(compareKindThenId);
  placeRing(outer, maxRadius(positions) + 1, positions);
  const projects = data.nodes.filter((node) => node.kind === "project").sort(compareKindThenId);
  placeRing(projects, maxRadius(positions) + 1, positions);
  return positions;
};
