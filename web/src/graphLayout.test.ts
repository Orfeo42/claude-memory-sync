import { describe, expect, it } from "vitest";
import { makeGraph, makeGraphNode } from "./graphData";
import { ENTRY_OFFSET, ROW_CAPACITY, ROW_SPACING, layoutHierarchy } from "./graphLayout";
import type { Point } from "./graphLayout";
import type { GraphNode } from "./types";

const topic = (slug: string, overrides: Partial<GraphNode> = {}): GraphNode =>
  makeGraphNode({ id: `topics/${slug}.md`, kind: "topic", name: slug, depth: 0, total: 0, ...overrides });

const entry = (id: string, topics: string[]): GraphNode =>
  makeGraphNode({ id, kind: "memory", name: id, topics, topic_ids: topics.map((slug) => `topics/${slug}.md`), depth: 1 });

const radius = (point: Point | undefined): number => Math.hypot(point?.x ?? NaN, point?.y ?? NaN);

const angle = (point: Point | undefined): number => {
  const raw = Math.atan2(point?.y ?? NaN, point?.x ?? NaN);
  return raw < 0 ? raw + 2 * Math.PI : raw;
};

const layout = (nodes: GraphNode[]): Map<string, Point> => layoutHierarchy(makeGraph({ nodes, edges: [] }));

const twoRoots = [topic("a", { total: 3 }), topic("b", { total: 1 })];

describe("layoutHierarchy", () => {
  it("puts a single root at the centre", () => {
    const positions = layout([topic("a", { total: 2 })]);
    expect(radius(positions.get("topics/a.md"))).toBeCloseTo(0, 9);
  });

  it("puts several roots on the innermost ring", () => {
    const positions = layout(twoRoots);
    expect(radius(positions.get("topics/a.md"))).toBeCloseTo(1, 9);
    expect(radius(positions.get("topics/b.md"))).toBeCloseTo(1, 9);
  });

  it("puts a child one ring beyond its parent", () => {
    const positions = layout([topic("a", { total: 2 }), topic("c", { parent_id: "topics/a.md", depth: 1, total: 1 })]);
    expect(radius(positions.get("topics/c.md"))).toBeCloseTo(1, 9);
  });

  it("puts a child of one of several roots on ring depth plus one", () => {
    const positions = layout([...twoRoots, topic("c", { parent_id: "topics/b.md", depth: 1 })]);
    expect(radius(positions.get("topics/c.md"))).toBeCloseTo(2, 9);
  });

  it("gives roots spans proportional to their weight", () => {
    const positions = layout(twoRoots);
    expect(angle(positions.get("topics/a.md"))).toBeCloseTo((2 * Math.PI * (2 / 3)) / 2, 9);
    expect(angle(positions.get("topics/b.md"))).toBeCloseTo(2 * Math.PI * (2 / 3) + (2 * Math.PI * (1 / 3)) / 2, 9);
  });

  it("orders equal weights by id", () => {
    const positions = layout([topic("z"), topic("y")]);
    expect(angle(positions.get("topics/y.md"))).toBeLessThan(angle(positions.get("topics/z.md")));
  });

  it("keeps a child angle inside its parent span", () => {
    const positions = layout([
      topic("a", { total: 3 }),
      topic("b", { total: 1 }),
      topic("c", { parent_id: "topics/a.md", depth: 1, total: 1 }),
      topic("d", { parent_id: "topics/a.md", depth: 1, total: 1 }),
    ]);
    const spanEnd = 2 * Math.PI * (2 / 3);
    expect(angle(positions.get("topics/c.md"))).toBeGreaterThan(0);
    expect(angle(positions.get("topics/c.md"))).toBeLessThan(spanEnd);
    expect(angle(positions.get("topics/d.md"))).toBeLessThan(spanEnd);
  });

  it("places an entry around its deepest topic", () => {
    const positions = layout([
      topic("a", { total: 2 }),
      topic("c", { parent_id: "topics/a.md", depth: 1, total: 1 }),
      entry("m", ["a", "c"]),
    ]);
    expect(radius(positions.get("m"))).toBeCloseTo(radius(positions.get("topics/c.md")) + ENTRY_OFFSET, 9);
  });

  it("breaks a depth tie by the smallest topic id", () => {
    const positions = layout([...twoRoots, entry("m", ["b", "a"])]);
    expect(radius(positions.get("m"))).toBeCloseTo(1 + ENTRY_OFFSET, 9);
    expect(angle(positions.get("m"))).toBeLessThan(2 * Math.PI * (2 / 3));
  });

  it("uses concentric rows for many entries", () => {
    const entries = Array.from({ length: ROW_CAPACITY + 1 }, (_, index) => entry(`m${String(index).padStart(2, "0")}`, ["a"]));
    const positions = layout([topic("a", { total: 13 }), ...entries]);
    expect(radius(positions.get("m00"))).toBeCloseTo(ENTRY_OFFSET, 9);
    expect(radius(positions.get(`m${String(ROW_CAPACITY).padStart(2, "0")}`))).toBeCloseTo(ENTRY_OFFSET + ROW_SPACING, 9);
  });

  it("puts nodes outside the tree on one ring beyond it", () => {
    const positions = layout([
      topic("a", { total: 1 }),
      entry("m", ["a"]),
      makeGraphNode({ id: "r", kind: "rule" }),
      makeGraphNode({ id: "free", kind: "memory", topics: [] }),
    ]);
    expect(radius(positions.get("r"))).toBeCloseTo(ENTRY_OFFSET + 1, 9);
    expect(radius(positions.get("free"))).toBeCloseTo(ENTRY_OFFSET + 1, 9);
  });

  it("groups the outer ring by kind then id", () => {
    const positions = layout([
      makeGraphNode({ id: "z", kind: "agent" }),
      makeGraphNode({ id: "a", kind: "rule" }),
    ]);
    expect(angle(positions.get("z"))).toBeLessThan(angle(positions.get("a")));
  });

  it("puts projects outside the outer ring", () => {
    const positions = layout([
      topic("a"),
      makeGraphNode({ id: "r", kind: "rule" }),
      makeGraphNode({ id: "projects/p", kind: "project" }),
    ]);
    expect(radius(positions.get("projects/p"))).toBeGreaterThan(radius(positions.get("r")));
  });

  it("returns the same coordinates for the same input", () => {
    const nodes = [...twoRoots, entry("m", ["a"]), makeGraphNode({ id: "r", kind: "rule" })];
    expect(layout(nodes)).toEqual(layout(nodes));
  });

  it("does not hang on a parent cycle and still places every topic", () => {
    const positions = layout([topic("a", { parent_id: "topics/b.md", total: 1 }), topic("b", { parent_id: "topics/a.md", depth: 1 })]);
    expect(positions.has("topics/a.md")).toBe(true);
    expect(positions.has("topics/b.md")).toBe(true);
  });

  it("treats a parent that is not in the data as a root", () => {
    const positions = layout([topic("a", { parent_id: "topics/gone.md" })]);
    expect(radius(positions.get("topics/a.md"))).toBeCloseTo(0, 9);
  });
});
