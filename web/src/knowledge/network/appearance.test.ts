import { describe, expect, it } from "vitest";
import { edgeAppearance, nodeAppearance } from "./appearance";
import type { View } from "./appearance";
import { addIsolated, buildNetwork } from "./buildGraph";
import type { NetworkGraph } from "./buildGraph";
import { readCanvasColors } from "./canvasColors";
import { sampleGraph } from "./fixtures";

const view = (overrides: Partial<View> = {}): View => ({
  colors: { ...readCanvasColors("light"), faded: "faded", activeEdge: "active" },
  colorBy: "project",
  sizeBy: "connections",
  ranked: ["HOME-alpha"],
  highlight: null,
  selected: null,
  hovered: null,
  scale: 1,
  crowded: new Set(),
  ...overrides,
});

const sample = (): NetworkGraph => {
  const { graph: built, isolated } = buildNetwork(sampleGraph());
  addIsolated(built, isolated);
  return built;
};

describe("nodeAppearance", () => {
  it("leaves labels to the renderer at rest", () => {
    expect(nodeAppearance(sample(), "a", view()).labelVisibility).toBe("auto");
  });

  it("highlights a node with its neighbours and fades the rest", () => {
    const built = sample();
    const state = view({ hovered: "a" });
    expect(nodeAppearance(built, "a", state).backdropVisibility).toBe("visible");
    expect(nodeAppearance(built, "b", state).labelVisibility).toBe("visible");
    expect(nodeAppearance(built, "lonely", state)).toMatchObject({ color: "faded", labelVisibility: "hidden" });
  });

  it("enlarges the selected node and ignores a selection that is not shown", () => {
    const built = sample();
    const plain = nodeAppearance(built, "a", view()).size ?? 0;
    expect(nodeAppearance(built, "a", view({ selected: "a" })).size).toBeGreaterThan(plain);
    expect(nodeAppearance(built, "b", view({ selected: "gone" })).labelVisibility).toBe("auto");
  });

  it("drops a neighbour label that would cover a stronger one", () => {
    const state = view({ hovered: "a", crowded: new Set(["b"]) });
    expect(nodeAppearance(sample(), "b", state).labelVisibility).toBe("hidden");
  });

  it("fades everything outside the highlighted legend entry", () => {
    const state = view({ highlight: "topic" });
    expect(nodeAppearance(sample(), "a", state).color).toBe("faded");
    expect(nodeAppearance(sample(), "t", state).color).not.toBe("faded");
  });
});

describe("edgeAppearance", () => {
  it("shows only the edges of the active node", () => {
    const built = sample();
    const [first = "", second = ""] = built.edges();
    const state = view({ selected: "b" });
    expect(edgeAppearance(built, first, state).color).toBe("active");
    expect(edgeAppearance(built, second, state).visibility).toBe("hidden");
  });

  it("is quiet at rest and faded while a legend entry is highlighted", () => {
    const built = sample();
    const [first = ""] = built.edges();
    expect(edgeAppearance(built, first, view()).size).toBe(1.2);
    expect(edgeAppearance(built, first, view({ highlight: "topic" })).color).toBe("faded");
  });
});
