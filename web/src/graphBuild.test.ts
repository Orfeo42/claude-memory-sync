import { describe, expect, it } from "vitest";
import { buildGraph } from "./graphBuild";
import { makeGraph, makeGraphNode } from "./graphData";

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
});
