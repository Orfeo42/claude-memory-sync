import type { Graph, GraphNode, GraphReport, NodeDetail } from "./types";

export const makeGraphNode = (overrides: Partial<GraphNode> = {}): GraphNode => ({
  id: "global/rules/go.md",
  kind: "rule",
  project: "",
  name: "go.md",
  type: "",
  description: "Go rules",
  bytes: 2048,
  lines: 40,
  last_commit: 1760000000,
  indexed: true,
  scoped: false,
  in_degree: 3,
  out_degree: 1,
  broken_links: 0,
  orphan: false,
  promotion_candidate: false,
  uses: 0,
  topics: [],
  depth: -1,
  total: 0,
  children: 0,
  ...overrides,
});

export const makeGraph = (overrides: Partial<Graph> = {}): Graph => ({
  built_from: "abc123",
  generated_at: "2026-11-06T10:00:00Z",
  nodes: [
    makeGraphNode(),
    makeGraphNode({ id: "projects/alpha/memory/a.md", project: "alpha", kind: "memory", name: "a.md" }),
  ],
  edges: [
    {
      source: "projects/alpha/memory/a.md",
      target: "global/rules/go.md",
      kind: "link",
      provenance: "extracted",
      cross_project: true,
      ambiguous: false,
    },
  ],
  broken_links: [],
  index_gaps: [],
  ...overrides,
});

export const makeReport = (): GraphReport => ({
  built_from: "abc123",
  generated_at: "2026-11-06T10:00:00Z",
  counts: {
    nodes: 10,
    edges: 12,
    broken_links: 1,
    orphans: 2,
    unindexed: 1,
    dangling: 1,
    promotion: 3,
    forget_candidates: 1,
    topics: 2,
    untopiced: 4,
    roots: 1,
    max_depth: 1,
  },
  hubs: [
    { id: "global/rules/go.md", name: "go.md", project: "", kind: "rule", in_degree: 5, linking_projects: 3, promotion_candidate: true },
    { id: "global/rules/py.md", name: "py.md", project: "", kind: "rule", in_degree: 4, linking_projects: 1, promotion_candidate: false },
  ],
  orphans: [{ id: "projects/beta/memory/o.md", name: "o.md", project: "beta", kind: "memory" }],
  forget_candidates: [{ id: "projects/beta/memory/f.md", name: "f.md", project: "beta", kind: "memory" }],
  usage_since: "2026-09-07",
  broken_links: [{ source: "projects/alpha/memory/a.md", target: "missing.md" }],
  index_gaps: [
    { project: "alpha", kind: "unindexed", path: "projects/alpha/memory/u.md" },
    { project: "alpha", kind: "dangling", path: "projects/alpha/memory/gone.md" },
  ],
  topics: [
    { slug: "testing", description: "How we test", parent: "", members: 5, depth: 0, total: 7, children: 1 },
    { slug: "unit-tests", description: "Unit test style", parent: "testing", members: 2, depth: 1, total: 2, children: 0 },
  ],
  untopiced: [{ project: "alpha", count: 4 }],
});

export const makeNodeDetail = (): NodeDetail => ({
  node: makeGraphNode({
    name: "a.md",
    id: "projects/alpha/memory/a.md",
    project: "alpha",
    kind: "memory",
    topics: ["testing"],
    depth: 2,
  }),
  content: "# Heading\n\nbody text",
  links_out: [
    { id: "global/rules/go.md", name: "go.md", project: "", kind: "rule", edge_kind: "link", provenance: "extracted" },
  ],
  links_in: [
    { id: "projects/alpha/memory/MEMORY.md", name: "MEMORY.md", project: "alpha", kind: "index", edge_kind: "index", provenance: "extracted" },
  ],
  broken: ["missing.md"],
});

export const makeTopicDetail = (): NodeDetail => ({
  node: makeGraphNode({
    id: "topics/unit-tests.md",
    kind: "topic",
    name: "unit-tests",
    description: "Unit test style",
    parent: "testing",
    members: 2,
    depth: 1,
    total: 3,
    children: 1,
  }),
  content: "",
  links_out: [
    { id: "projects/alpha/memory/a.md", name: "a.md", project: "alpha", kind: "memory", edge_kind: "topic", provenance: "extracted" },
    { id: "topics/testing.md", name: "testing", project: "", kind: "topic", edge_kind: "parent", provenance: "extracted" },
  ],
  links_in: [
    { id: "topics/mocks.md", name: "mocks", project: "", kind: "topic", edge_kind: "parent", provenance: "extracted" },
  ],
  broken: [],
});

export const makeProjectDetail = (): NodeDetail => ({
  node: makeGraphNode({
    id: "projects/alpha",
    kind: "project",
    project: "alpha",
    name: "alpha",
    members: 1,
  }),
  content: "",
  links_out: [
    { id: "projects/alpha/memory/a.md", name: "a.md", project: "alpha", kind: "memory", edge_kind: "project", provenance: "extracted" },
  ],
  links_in: [],
  broken: [],
});
