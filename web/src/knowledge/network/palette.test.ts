import { describe, expect, it } from "vitest";
import { node } from "./fixtures";
import { colorKey, colorName, legendEntries, rankProjects } from "./palette";

const many = Array.from({ length: 10 }, (_, index) =>
  Array.from({ length: 10 - index }, (__, copy) =>
    node(`${String(index)}-${String(copy)}`, { project: `p${String(index)}` }),
  ),
).flat();

describe("palette", () => {
  it("ranks the biggest projects and ignores topics", () => {
    const ranked = rankProjects([...many, node("t", { kind: "topic", project: "" })]);
    expect(ranked).toEqual(["p0", "p1", "p2", "p3", "p4", "p5", "p6"]);
  });

  it("gives small projects one neutral colour", () => {
    const ranked = rankProjects(many);
    const small = node("x", { project: "p9" });
    expect(colorKey(small, "project", ranked)).toBe("other");
    expect(colorName(small, "project", ranked)).toBe("gray");
    expect(colorName(node("y", { project: "p0" }), "project", ranked)).toBe("indigo");
  });

  it("keeps topics apart in both modes", () => {
    const topic = node("t", { kind: "topic", project: "" });
    expect(colorName(topic, "project", [])).toBe("orange");
    expect(colorName(topic, "kind", [])).toBe("orange");
    expect(colorKey(topic, "kind", [])).toBe("topic");
    expect(colorKey(node("r", { kind: "rule" }), "kind", [])).toBe("rule");
  });

  it("lists only what is shown, topics first and others last", () => {
    const ranked = rankProjects(many);
    const shown = [node("o", { project: "p9" }), node("b", { project: "p1" }), node("t", { kind: "topic" }), node("g", { project: "p0" })];
    expect(legendEntries(shown, "project", ranked).map((entry) => entry.label)).toEqual([
      "Topic",
      "p0",
      "p1",
      "Other projects",
    ]);
    expect(legendEntries(shown, "kind", ranked).map((entry) => entry.label)).toEqual(["Topic", "Note"]);
  });
});
