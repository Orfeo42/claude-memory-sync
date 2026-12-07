import { describe, expect, it } from "vitest";
import { SELECTED_ATTRIBUTE, buildGraph, reduceNode } from "./graphBuild";
import { makeGraph, makeGraphNode } from "./graphData";
import { DIMMED_COLOR, EDGE_COLORS, KIND_COLORS } from "./graphStyle";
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
      makeGraphNode({ id: "t", kind: "topic", name: "t", members: 4 }),
      makeGraphNode({ id: "m", kind: "memory", name: "m", in_degree: 0 }),
      makeGraphNode({ id: "p", kind: "project", name: "p", project: "p" }),
    ],
    edges: [
      makeEdge({ source: "t", target: "m", kind: "topic" }),
      makeEdge({ source: "p", target: "m", kind: "project" }),
      makeEdge({ source: "t", target: "p", kind: "parent" }),
    ],
  });

  it("colours and sizes topic nodes as centres with a forced label", () => {
    const graph = buildGraph(topicData, "links");
    expect(graph.getNodeAttribute("t", "color")).toBe(KIND_COLORS.topic);
    expect(graph.getNodeAttribute("t", "size")).toBe(12);
    expect(graph.getNodeAttribute("t", "forceLabel")).toBe(true);
    expect(graph.getNodeAttribute("m", "forceLabel")).toBe(false);
  });

  it("gives project nodes the muted colour and a small fixed size", () => {
    const graph = buildGraph(topicData, "links");
    expect(graph.getNodeAttribute("p", "color")).toBe(KIND_COLORS.project);
    expect(graph.getNodeAttribute("p", "size")).toBe(3);
  });

  it("gives project edges a low weight and a faint colour", () => {
    const graph = buildGraph(topicData, "links");
    const [edge] = graph.edges("p", "m");
    expect(graph.getEdgeAttribute(edge, "weight")).toBe(0.05);
    expect(graph.getEdgeAttribute(edge, "color")).toBe(EDGE_COLORS.project);
  });

  it("gives topic and parent edges a high weight and distinct colours", () => {
    const graph = buildGraph(topicData, "links");
    const [topic] = graph.edges("t", "m");
    const [parent] = graph.edges("t", "p");
    expect(graph.getEdgeAttribute(topic, "weight")).toBe(2);
    expect(graph.getEdgeAttribute(parent, "weight")).toBe(2);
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
});
