import type Graphology from "graphology";
import { describe, expect, it } from "vitest";
import { SELECTED_ATTRIBUTE, buildGraph, reduceEdge, reduceNode } from "./graphBuild";
import { makeGraph, makeGraphNode } from "./graphData";
import { DIMMED_COLOR, EDGE_COLORS, KIND_COLORS, topicColor } from "./graphStyle";
import { isStringArray } from "./types";
import type { GraphEdge } from "./types";

const makeEdge = (overrides: Partial<GraphEdge>): GraphEdge => ({
  source: "t",
  target: "m",
  kind: "topic",
  provenance: "extracted",
  cross_project: false,
  ambiguous: false,
  ...overrides,
});

describe("buildGraph", () => {
  const data = makeGraph({
    nodes: [
      makeGraphNode({ id: "a", in_degree: 4, uses: 0 }),
      makeGraphNode({ id: "b", in_degree: 0, uses: 9 }),
    ],
    edges: [],
  });

  it("sizes nodes by links", () => {
    const graph = buildGraph(data, "links");
    expect(graph.getNodeAttribute("a", "size")).toBe(8);
    expect(graph.getNodeAttribute("b", "size")).toBe(4);
  });

  it("sizes nodes by uses", () => {
    const graph = buildGraph(data, "uses");
    expect(graph.getNodeAttribute("a", "size")).toBe(4);
    expect(graph.getNodeAttribute("b", "size")).toBe(10);
  });

  const topicData = makeGraph({
    nodes: [
      makeGraphNode({ id: "t", kind: "topic", name: "t", members: 4, depth: 0, total: 4 }),
      makeGraphNode({ id: "m", kind: "memory", name: "m", in_degree: 0 }),
      makeGraphNode({ id: "p", kind: "project", name: "p", project: "p" }),
    ],
    edges: [
      makeEdge({ source: "t", target: "m", kind: "topic" }),
      makeEdge({ source: "p", target: "m", kind: "project" }),
      makeEdge({ source: "t", target: "p", kind: "parent" }),
    ],
  });

  it("colours and sizes topic nodes by depth and total with a forced label", () => {
    const graph = buildGraph(topicData, "links");
    expect(graph.getNodeAttribute("t", "color")).toBe(topicColor(0));
    expect(graph.getNodeAttribute("t", "size")).toBe(12);
    expect(graph.getNodeAttribute("t", "forceLabel")).toBe(true);
    expect(graph.getNodeAttribute("m", "forceLabel")).toBe(false);
  });

  it("gives project nodes the muted colour and a small fixed size", () => {
    const graph = buildGraph(topicData, "links");
    expect(graph.getNodeAttribute("p", "color")).toBe(KIND_COLORS.project);
    expect(graph.getNodeAttribute("p", "size")).toBe(5);
  });

  it("gives project edges a faint colour", () => {
    const graph = buildGraph(topicData, "links");
    const edge = edgeBetween(graph, "p", "m");
    expect(graph.getEdgeAttribute(edge, "color")).toBe(EDGE_COLORS.project);
  });

  it("forces the label of project nodes and shortens the HOME prefix", () => {
    const graph = buildGraph(
      makeGraph({
        nodes: [makeGraphNode({ id: "p", kind: "project", name: "HOME-x", project: "HOME-x" })],
        edges: [],
      }),
      "links",
    );
    expect(graph.getNodeAttribute("p", "forceLabel")).toBe(true);
    expect(graph.getNodeAttribute("p", "label")).toBe("x");
    expect(reduceNode(graph, "p", true)).toEqual({ labelVisibility: "visible" });
  });

  it("draws parent edges thicker than topic edges, in distinct colours", () => {
    const graph = buildGraph(topicData, "links");
    const [topic] = graph.edges("t", "m");
    const [parent] = graph.edges("t", "p");
    expect(graph.getEdgeAttribute(topic, "size")).toBe(1);
    expect(graph.getEdgeAttribute(parent, "size")).toBe(2);
    expect(graph.getEdgeAttribute(topic, "color")).not.toBe(graph.getEdgeAttribute(parent, "color"));
  });

  it("keeps the selection and its neighbours and forces topic labels", () => {
    const graph = buildGraph(topicData, "links");
    graph.setAttribute(SELECTED_ATTRIBUTE, "p");
    expect(reduceNode(graph, "m", false)).toEqual({});
    expect(reduceNode(graph, "p", false)).toEqual({});
    expect(reduceNode(graph, "t", true)).toEqual({ labelVisibility: "visible" });
  });

  it("dims a node that is not linked to the selection", () => {
    const graph = buildGraph(
      makeGraph({
        nodes: [makeGraphNode({ id: "a" }), makeGraphNode({ id: "b" })],
        edges: [],
      }),
      "links",
    );
    graph.setAttribute(SELECTED_ATTRIBUTE, "a");
    expect(reduceNode(graph, "b", false)).toEqual({ color: DIMMED_COLOR, labelVisibility: "hidden" });
  });

  it("forces the label of a topic when nothing is selected", () => {
    const graph = buildGraph(topicData, "links");
    expect(reduceNode(graph, "t", true)).toEqual({ labelVisibility: "visible" });
    expect(reduceNode(graph, "m", false)).toEqual({});
  });

  it("ignores a selection that is not in the graph", () => {
    const graph = buildGraph(topicData, "links");
    graph.setAttribute(SELECTED_ATTRIBUTE, "missing");
    expect(reduceNode(graph, "m", false)).toEqual({});
  });

  const edgeBetween = (graph: Graphology, source: string, target: string): string => {
    const edge = graph.edges(source, target)[0];
    if (edge === undefined) {
      throw new Error(`no edge ${source} -> ${target}`);
    }
    return edge;
  };

  const ringData = (withProjects: boolean) =>
    makeGraph({
      nodes: [
        makeGraphNode({ id: "t", kind: "topic", name: "t", members: 2 }),
        makeGraphNode({ id: "m1", kind: "memory", name: "m1" }),
        makeGraphNode({ id: "m2", kind: "memory", name: "m2" }),
        ...(withProjects
          ? [
              makeGraphNode({ id: "pa", kind: "project", name: "pa", project: "pa" }),
              makeGraphNode({ id: "pb", kind: "project", name: "pb", project: "pb" }),
              makeGraphNode({ id: "pc", kind: "project", name: "pc", project: "pc" }),
            ]
          : []),
      ],
      edges: [
        makeEdge({ source: "t", target: "m1", kind: "topic" }),
        makeEdge({ source: "t", target: "m2", kind: "topic" }),
        ...(withProjects
          ? [
              makeEdge({ source: "pa", target: "m1", kind: "project" }),
              makeEdge({ source: "pb", target: "m2", kind: "project" }),
              makeEdge({ source: "pc", target: "m1", kind: "project" }),
            ]
          : []),
      ],
    });

  it("does not move other nodes because of project nodes and edges", () => {
    const withProjects = buildGraph(ringData(true), "links");
    const without = buildGraph(ringData(false), "links");
    ["t", "m1", "m2"].forEach((id) => {
      expect(Number(withProjects.getNodeAttribute(id, "x"))).toBeCloseTo(Number(without.getNodeAttribute(id, "x")), 9);
      expect(Number(withProjects.getNodeAttribute(id, "y"))).toBeCloseTo(Number(without.getNodeAttribute(id, "y")), 9);
    });
  });

  it("places project nodes outside the tree", () => {
    const graph = buildGraph(ringData(true), "links");
    const radius = (id: string): number =>
      Math.hypot(Number(graph.getNodeAttribute(id, "x")), Number(graph.getNodeAttribute(id, "y")));
    expect(radius("pa")).toBeGreaterThan(radius("m1"));
    expect(radius("pa")).toBeCloseTo(radius("pb"), 9);
  });

  const treeData = makeGraph({
    nodes: [
      makeGraphNode({ id: "topics/root.md", kind: "topic", name: "root", depth: 0, total: 2, children: 1 }),
      makeGraphNode({ id: "topics/leaf.md", kind: "topic", name: "leaf", parent: "root", parent_id: "topics/root.md", depth: 1, total: 1 }),
      makeGraphNode({ id: "topics/other.md", kind: "topic", name: "other", depth: 0, total: 1 }),
      makeGraphNode({ id: "m1", kind: "memory", name: "m1", topics: ["leaf"], topic_ids: ["topics/leaf.md"], depth: 2 }),
      makeGraphNode({ id: "m2", kind: "memory", name: "m2", topics: ["other"], topic_ids: ["topics/other.md"], depth: 1 }),
    ],
    edges: [
      makeEdge({ source: "topics/leaf.md", target: "topics/root.md", kind: "parent" }),
      makeEdge({ source: "topics/leaf.md", target: "m1", kind: "topic" }),
      makeEdge({ source: "topics/other.md", target: "m2", kind: "topic" }),
    ],
  });

  it("precomputes the subtree of a topic as descendant topics and their entries", () => {
    const graph = buildGraph(treeData, "links");
    const subtree: unknown = graph.getNodeAttribute("topics/root.md", "subtree");
    expect(isStringArray(subtree) ? [...subtree].sort() : null).toEqual([
      "m1",
      "topics/leaf.md",
      "topics/root.md",
    ]);
  });

  it("keeps the whole subtree of the selected topic undimmed", () => {
    const graph = buildGraph(treeData, "links");
    graph.setAttribute(SELECTED_ATTRIBUTE, "topics/root.md");
    expect(reduceNode(graph, "m1", false)).toEqual({});
    expect(reduceNode(graph, "topics/leaf.md", true)).toEqual({ labelVisibility: "visible" });
  });

  it("dims nodes outside the subtree of the selected topic", () => {
    const graph = buildGraph(treeData, "links");
    graph.setAttribute(SELECTED_ATTRIBUTE, "topics/root.md");
    expect(reduceNode(graph, "m2", false)).toEqual({ color: DIMMED_COLOR, labelVisibility: "hidden" });
    expect(reduceNode(graph, "topics/other.md", true)).toEqual({ color: DIMMED_COLOR, labelVisibility: "hidden" });
  });

  it("hides a project edge when nothing is selected", () => {
    const graph = buildGraph(ringData(true), "links");
    const edge = edgeBetween(graph, "pa", "m1");
    expect(reduceEdge(graph, edge)).toEqual({ visibility: "hidden" });
  });

  it("shows a project edge when its project is selected", () => {
    const graph = buildGraph(ringData(true), "links");
    const edge = edgeBetween(graph, "pa", "m1");
    graph.setAttribute(SELECTED_ATTRIBUTE, "pa");
    expect(reduceEdge(graph, edge)).toEqual({});
  });

  it("shows a project edge when its entry is selected", () => {
    const graph = buildGraph(ringData(true), "links");
    const edge = edgeBetween(graph, "pa", "m1");
    graph.setAttribute(SELECTED_ATTRIBUTE, "m1");
    expect(reduceEdge(graph, edge)).toEqual({});
  });

  it("keeps a project edge hidden when another node is selected", () => {
    const graph = buildGraph(ringData(true), "links");
    const edge = edgeBetween(graph, "pa", "m1");
    graph.setAttribute(SELECTED_ATTRIBUTE, "m2");
    expect(reduceEdge(graph, edge)).toEqual({ visibility: "hidden" });
  });

  it("never hides edges of other kinds", () => {
    const graph = buildGraph(ringData(true), "links");
    const edge = edgeBetween(graph, "t", "m1");
    expect(reduceEdge(graph, edge)).toEqual({});
  });

  it("draws project edges in a muted colour, not white", () => {
    expect(EDGE_COLORS.project).not.toBe("#ffffff");
    expect(EDGE_COLORS.project).toBe("#cbd5e1");
  });
});
