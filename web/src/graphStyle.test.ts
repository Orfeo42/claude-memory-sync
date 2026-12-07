import { describe, expect, it } from "vitest";
import { makeGraphNode } from "./graphData";
import { TOPIC_DEPTH_COLORS, nodeSize, projectLabel, topicColor } from "./graphStyle";

describe("projectLabel", () => {
  it("strips a leading HOME- prefix", () => {
    expect(projectLabel("HOME-sviluppo-app")).toBe("sviluppo-app");
  });

  it("keeps the bare HOME key", () => {
    expect(projectLabel("HOME")).toBe("HOME");
  });

  it("keeps HOME- when it is not leading", () => {
    expect(projectLabel("x-HOME-y")).toBe("x-HOME-y");
  });
});

describe("nodeSize", () => {
  it("sizes a topic by the entries beneath it", () => {
    expect(nodeSize(makeGraphNode({ kind: "topic", total: 4, members: 100 }), "links")).toBe(12);
  });
});

describe("topicColor", () => {
  it("shades roots strongest", () => {
    expect(topicColor(0)).toBe(TOPIC_DEPTH_COLORS[0]);
  });

  it("uses the next shade one level down", () => {
    expect(topicColor(1)).toBe(TOPIC_DEPTH_COLORS[1]);
  });

  it("keeps the lightest shade for deep topics", () => {
    expect(topicColor(9)).toBe(TOPIC_DEPTH_COLORS[2]);
  });
});
