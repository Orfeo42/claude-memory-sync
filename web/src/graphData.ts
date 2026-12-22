import type { Graph, GraphNode, GraphReport, NodeDetail, PageRef } from "./types";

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
  scoped: false,
  in_degree: 3,
  out_degree: 1,
  connections: 4,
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
  topics: [
    { id: "topics/testing.md", slug: "testing", description: "How we test", parent: "", members: 5, depth: 0, total: 7, children: 1 },
    { id: "topics/unit-tests.md", slug: "unit-tests", description: "Unit test style", parent: "testing", members: 2, depth: 1, total: 2, children: 0 },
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
    topic_ids: ["topics/testing.md"],
    depth: 2,
  }),
  content: "# Heading\n\nbody text",
  links_out: [
    { id: "global/rules/go.md", name: "go.md", project: "", kind: "rule", edge_kind: "link", provenance: "extracted" },
  ],
  links_in: [
    { id: "projects/alpha/memory/b.md", name: "b.md", project: "alpha", kind: "memory", edge_kind: "link", provenance: "extracted" },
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
    parent_id: "topics/testing.md",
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

export const makeKnowledgeReport = (): GraphReport => ({
  ...makeReport(),
  topics: [
    { id: "topics/testing.md", slug: "testing", description: "How we test", parent: "", members: 5, depth: 0, total: 7, children: 1 },
    { id: "topics/unit-tests.md", slug: "unit-tests", description: "Unit test style", parent: "testing", members: 2, depth: 1, total: 3, children: 1 },
    { id: "topics/mocks.md", slug: "mocks", description: "Mock generation", parent: "unit-tests", members: 1, depth: 2, total: 1, children: 0 },
    { id: "topics/deploy.md", slug: "deploy", description: "Shipping to the cluster", parent: "", members: 2, depth: 0, total: 2, children: 0 },
  ],
});

export const makePageRef = (overrides: Partial<PageRef> = {}): PageRef => ({
  id: "projects/HOME-alpha/memory/a.md",
  name: "a.md",
  project: "HOME-alpha",
  description: "About a",
  ...overrides,
});

export const makeTopicPageDetail = (): NodeDetail => ({
  node: makeGraphNode({
    id: "topics/unit-tests.md",
    kind: "topic",
    name: "unit-tests",
    description: "Unit test style",
    parent: "testing",
    parent_id: "topics/testing.md",
    members: 2,
    depth: 1,
    total: 3,
    children: 1,
  }),
  content: "",
  links_out: [],
  links_in: [],
  broken: [],
  page: {
    parent: makePageRef({ id: "topics/testing.md", name: "testing", project: "", description: "How we test" }),
    related: [{ ...makePageRef({ id: "topics/deploy.md", name: "deploy", project: "", description: "Shipping" }), reason: "tests gate deploys" }],
    facts: [{ text: "Tests use table-driven cases.", sources: [makePageRef()] }],
    children: [makePageRef({ id: "topics/mocks.md", name: "mocks", project: "", description: "Mock generation" })],
    notes: [makePageRef({ id: "projects/HOME-alpha/memory/b.md", name: "b.md", description: "About b" })],
  },
});

export const makeNoteDetail = (): NodeDetail => ({
  node: makeGraphNode({
    id: "projects/HOME-alpha/memory/a.md",
    kind: "memory",
    project: "HOME-alpha",
    name: "a.md",
    description: "About a",
    topics: ["testing", "unit-tests"],
    topic_ids: ["topics/testing.md", "topics/unit-tests.md"],
  }),
  content: "---\nname: a\ndescription: About a\n---\n# Heading\n\nbody text",
  links_out: [],
  links_in: [],
  broken: [],
});
