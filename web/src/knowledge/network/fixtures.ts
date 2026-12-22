import type { Graph, GraphEdge, GraphNode, NodeDetail } from "../../types";

export const node = (id: string, overrides: Partial<GraphNode> = {}): GraphNode => ({
  id,
  kind: "memory",
  project: "HOME-alpha",
  name: id,
  type: "",
  description: "",
  bytes: 2048,
  lines: 40,
  last_commit: 1760000000,
  scoped: false,
  in_degree: 0,
  out_degree: 0,
  connections: 0,
  broken_links: 0,
  orphan: false,
  promotion_candidate: false,
  uses: 0,
  topics: [],
  topic_ids: [],
  parent_id: "",
  depth: -1,
  total: 0,
  children: 0,
  ...overrides,
});

export const edge = (source: string, target: string, kind: GraphEdge["kind"] = "link"): GraphEdge => ({
  source,
  target,
  kind,
  provenance: "extracted",
  cross_project: false,
  ambiguous: false,
});

export const graph = (nodes: GraphNode[], edges: GraphEdge[] = []): Graph => ({
  built_from: "abc",
  generated_at: "2026-11-06T10:00:00Z",
  nodes,
  edges,
  broken_links: [],
});

export const sampleGraph = (): Graph =>
  graph(
    [
      node("a", { connections: 2 }),
      node("b", { project: "", kind: "rule" }),
      node("t", { kind: "topic", project: "", connections: 9 }),
      node("lonely"),
    ],
    [edge("a", "b"), edge("t", "a", "topic")],
  );

export const noteDetail = (): NodeDetail => ({
  node: node("a", {
    name: "note-a",
    description: "About a",
    connections: 2,
    uses: 7,
    last_used: "2026-11-30",
    topics: ["testing"],
    topic_ids: ["topics/testing.md"],
  }),
  content: "---\nname: a\n---\n# Heading\n\nbody text",
  links_out: [
    { id: "b", name: "note-b", project: "", kind: "rule", edge_kind: "link", provenance: "inferred" },
  ],
  links_in: [],
  broken: ["missing.md"],
});

const ref = (id: string): { id: string; name: string; project: string; description: string } => ({
  id,
  name: id,
  project: "HOME-alpha",
  description: `About ${id}`,
});

export const topicDetail = (): NodeDetail => ({
  node: node("t", { kind: "topic", name: "unit-tests", project: "", members: 2, total: 3, depth: 1 }),
  content: "",
  links_out: [],
  links_in: [],
  broken: [],
  page: {
    parent: ref("testing"),
    related: [{ ...ref("deploy"), reason: "tests gate deploys" }],
    facts: [{ text: "Tests use table-driven cases.", sources: [ref("source-note")] }],
    children: [ref("mocks")],
    notes: [ref("note-b")],
  },
});
