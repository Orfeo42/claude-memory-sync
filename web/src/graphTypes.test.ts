import { describe, expect, it } from "vitest";
import { makeGraph, makeGraphNode, makeNodeDetail, makeReport, makeTopicPageDetail } from "./graphData";
import { isGraph, isGraphReport, isNodeDetail, isNodeKind } from "./types";

describe("graph guards", () => {
  it("accepts valid samples", () => {
    expect(isGraph(makeGraph())).toBe(true);
    expect(isGraphReport(makeReport())).toBe(true);
    expect(isNodeDetail(makeNodeDetail())).toBe(true);
  });

  it("accepts topic and project node kinds and the new edge kinds", () => {
    const nodes = [
      makeGraphNode({ id: "topics/x.md", kind: "topic", members: 2, parent: "y" }),
      makeGraphNode({ id: "projects/alpha", kind: "project", members: 1 }),
    ];
    const edges = [
      { source: "a", target: "b", kind: "topic", provenance: "extracted", cross_project: false, ambiguous: false },
      { source: "a", target: "b", kind: "parent", provenance: "extracted", cross_project: false, ambiguous: false },
      { source: "a", target: "b", kind: "project", provenance: "extracted", cross_project: false, ambiguous: false },
    ];
    expect(isGraph({ ...makeGraph(), nodes, edges })).toBe(true);
    expect(isNodeKind("topic")).toBe(true);
    expect(isNodeKind("project")).toBe(true);
  });

  it("accepts a related edge with a reason and a topic page", () => {
    const edges = [
      { source: "a", target: "b", kind: "related", provenance: "inferred", cross_project: false, ambiguous: false, reason: "same area" },
    ];
    expect(isGraph({ ...makeGraph(), edges })).toBe(true);
    expect(isGraph({ ...makeGraph(), edges: [{ ...edges[0], reason: 3 }] })).toBe(false);
    expect(isNodeDetail(makeTopicPageDetail())).toBe(true);
  });

  it("rejects a malformed topic page", () => {
    const detail = makeTopicPageDetail();
    expect(isNodeDetail({ ...detail, page: { ...detail.page, facts: [{ text: "x" }] } })).toBe(false);
    expect(isNodeDetail({ ...detail, page: { ...detail.page, related: [{ id: "a", name: "a", project: "", description: "" }] } })).toBe(false);
  });

  it("rejects a node without topics", () => {
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), topics: undefined }] })).toBe(false);
  });

  it("rejects a non-numeric members and a non-string parent", () => {
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), members: "2" }] })).toBe(false);
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), parent: 2 }] })).toBe(false);
  });

  it("rejects a report without topics or untopiced", () => {
    expect(isGraphReport({ ...makeReport(), topics: undefined })).toBe(false);
    expect(isGraphReport({ ...makeReport(), promotion_candidates: undefined })).toBe(false);
    expect(isGraphReport({ ...makeReport(), untopiced: undefined })).toBe(false);
    const report = makeReport();
    expect(isGraphReport({ ...report, counts: { ...report.counts, topics: undefined } })).toBe(false);
  });

  it("rejects a node without depth, total or children", () => {
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), depth: undefined }] })).toBe(false);
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), total: undefined }] })).toBe(false);
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), children: undefined }] })).toBe(false);
  });

  it("rejects a report without roots, max_depth or topic depth", () => {
    const report = makeReport();
    expect(isGraphReport({ ...report, counts: { ...report.counts, roots: undefined } })).toBe(false);
    expect(isGraphReport({ ...report, counts: { ...report.counts, max_depth: undefined } })).toBe(false);
    expect(isGraphReport({ ...report, topics: [{ id: "topics/x.md", slug: "x", description: "", parent: "", members: 1 }] })).toBe(false);
  });

  it("rejects an unknown node kind", () => {
    const bad = { ...makeGraph(), nodes: [{ ...makeGraphNode(), kind: "nope" }] };
    expect(isGraph(bad)).toBe(false);
  });

  it("rejects a graph with a bad edge", () => {
    const bad = { ...makeGraph(), edges: [{ source: "a" }] };
    expect(isGraph(bad)).toBe(false);
  });

  it("rejects a report without counts", () => {
    expect(isGraphReport({ ...makeReport(), counts: undefined })).toBe(false);
  });

  it("rejects a hub missing linking_projects", () => {
    const report = makeReport();
    const bad = { ...report, hubs: [{ id: "x", name: "x", project: "", kind: "rule", in_degree: 1, promotion_candidate: false }] };
    expect(isGraphReport(bad)).toBe(false);
  });

  it("rejects a hub missing promotion_candidate", () => {
    const bad = {
      ...makeReport(),
      hubs: [{ id: "x", name: "x", project: "", kind: "rule", in_degree: 1, linking_projects: 1 }],
    };
    expect(isGraphReport(bad)).toBe(false);
  });

  it("rejects a node without uses", () => {
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), uses: undefined }] })).toBe(false);
  });

  it("rejects a node with a non-string last_used", () => {
    expect(isGraph({ ...makeGraph(), nodes: [{ ...makeGraphNode(), last_used: 3 }] })).toBe(false);
    expect(isGraph({ ...makeGraph(), nodes: [makeGraphNode({ last_used: "2026-11-02" })] })).toBe(true);
  });

  it("rejects a report without forget candidates or their count", () => {
    expect(isGraphReport({ ...makeReport(), forget_candidates: undefined })).toBe(false);
    const report = makeReport();
    expect(isGraphReport({ ...report, counts: { ...report.counts, forget_candidates: undefined } })).toBe(false);
  });

  it("accepts a report without usage_since and rejects a non-string one", () => {
    expect(isGraphReport({ ...makeReport(), usage_since: undefined })).toBe(true);
    expect(isGraphReport({ ...makeReport(), usage_since: 5 })).toBe(false);
  });

  it("rejects node detail with non-string broken entries", () => {
    expect(isNodeDetail({ ...makeNodeDetail(), broken: [1] })).toBe(false);
    expect(isNodeDetail(null)).toBe(false);
  });
});
