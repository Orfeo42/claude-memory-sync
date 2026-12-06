import { describe, expect, it } from "vitest";
import { makeGraph, makeGraphNode, makeNodeDetail, makeReport } from "./graphData";
import { isGraph, isGraphReport, isNodeDetail } from "./types";

describe("graph guards", () => {
  it("accepts valid samples", () => {
    expect(isGraph(makeGraph())).toBe(true);
    expect(isGraphReport(makeReport())).toBe(true);
    expect(isNodeDetail(makeNodeDetail())).toBe(true);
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
