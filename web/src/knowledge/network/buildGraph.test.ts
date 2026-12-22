import { describe, expect, it } from "vitest";
import { addIsolated, buildNetwork, nodeSize } from "./buildGraph";
import { edge, graph, node, sampleGraph } from "./fixtures";

describe("buildNetwork", () => {
  it("keeps nodes without links out of the layout and drops unknown edges", () => {
    const data = sampleGraph();
    data.edges.push(edge("a", "gone"));
    const { graph: built, isolated } = buildNetwork(data);
    expect(built.nodes()).toEqual(["a", "b", "t"]);
    expect(built.size).toBe(2);
    expect(isolated.map((item) => item.node.id)).toEqual(["lonely"]);
    expect(built.getNodeAttributes("t").shape).toBe("diamond");
  });

  it("weighs links above topic membership", () => {
    const { graph: built } = buildNetwork(sampleGraph());
    const weights = built.mapEdges((_key, attributes) => attributes.weight);
    expect(weights).toEqual([4, 1]);
  });

  it("starts from the same positions on every visit", () => {
    const first = buildNetwork(sampleGraph()).graph.getNodeAttributes("a");
    const second = buildNetwork(sampleGraph()).graph.getNodeAttributes("a");
    expect([first.x, first.y]).toEqual([second.x, second.y]);
  });

  it("puts isolated nodes in rows below the network", () => {
    const { graph: built, isolated } = buildNetwork(sampleGraph());
    addIsolated(built, isolated);
    const lowest = Math.min(...["a", "b", "t"].map((id) => built.getNodeAttributes(id).y));
    expect(built.getNodeAttributes("lonely").y).toBeLessThan(lowest);
  });

  it("places a graph with only isolated nodes", () => {
    const { graph: built, isolated } = buildNetwork(graph([node("a"), node("b")]));
    addIsolated(built, isolated);
    expect(built.order).toBe(2);
    expect(Number.isFinite(built.getNodeAttributes("b").x)).toBe(true);
  });
});

describe("nodeSize", () => {
  it("grows slowly with connections and uses and stays small", () => {
    expect(nodeSize(node("a"), "connections")).toBe(3);
    expect(nodeSize(node("a", { connections: 1000 }), "connections")).toBe(10);
    expect(nodeSize(node("a", { uses: 4 }), "uses")).toBeCloseTo(5.2);
    expect(nodeSize(node("t", { kind: "topic", connections: 1000 }), "connections")).toBe(16);
  });
});
