export type ProposalStatus =
  | "pending"
  | "approved"
  | "applying"
  | "applied"
  | "rejected"
  | "expired"
  | "failed";

export const FILE_CHANGES = ["new", "changed", "unchanged", "deleted", ""] as const;

export type FileChange = (typeof FILE_CHANGES)[number];

export type ProposalFile = {
  target_path: string;
  content: string;
  delete?: boolean;
  note?: string;
  change?: FileChange;
  diff?: string;
};

export type ProposalRecord = {
  id: string;
  source_flow: string;
  source_run: string;
  kind: string;
  name: string;
  status: ProposalStatus;
  created_at: string;
  updated_at: string;
  decided_at?: string | null;
  decided_by?: string | null;
  claimed_by?: string | null;
  claimed_until?: string | null;
  applied_sha?: string | null;
  error?: string | null;
  reason?: string;
  files?: ProposalFile[] | null;
};

export type Proposal = ProposalRecord & {
  file_count: number;
  deleted_count: number;
};

export type ProposalEvent = {
  id: number;
  proposal_id: string;
  from_status?: string | null;
  to_status: string;
  actor: string;
  note?: string | null;
  at: string;
};

export type ProposalDetail = {
  proposal: ProposalRecord;
  events: ProposalEvent[];
};

export type DecideResult = {
  proposal: ProposalRecord;
  apply_started: boolean;
};

export type RevisionResult = {
  applied: string[];
  proposal: ProposalRecord;
};

export type ChatRole = "user" | "assistant";

export type ChatMessage = {
  id: number;
  role: ChatRole;
  content: string;
};

export type ChatTurn = {
  role: ChatRole;
  content: string;
};

export type LibraryKind =
  | "instructions"
  | "rule"
  | "skill"
  | "skill-file"
  | "agent"
  | "other";

export type LibraryScope = "always" | "paths" | "on-demand";

export type LibraryFile = {
  path: string;
  kind: LibraryKind;
  name: string;
  description: string;
  bytes: number;
  lines: number;
  scope: LibraryScope;
  paths: string[];
  uses: number;
  pending_proposal: boolean;
};

export type Library = {
  always_loaded_bytes: number;
  files: LibraryFile[];
};

export type LibraryContent = {
  path: string;
  content: string;
  sha256: string;
  siblings: string[];
};

export type LibraryRevision = {
  content: string;
  base_sha256: string;
  diff: string;
};

export type ChangeDetail = Change & {
  diff: string;
};

export const MODELS = ["sonnet", "opus", "haiku"] as const;
export type Model = (typeof MODELS)[number];

export type RunStatus =
  "running" | "succeeded" | "failed" | "partial" | "interrupted";

export type StepStatus = "succeeded" | "failed" | "skipped" | "lossy";

export type Run = {
  id: string;
  flow: string;
  trigger: string;
  status: RunStatus;
  started_at: string;
  finished_at?: string | null;
  error?: string | null;
  summary?: Record<string, unknown> | null;
};

export type Step = {
  id: number;
  run_id: string;
  step: string;
  status: StepStatus;
  started_at: string;
  finished_at: string;
  error?: string | null;
  output_tail?: string | null;
};

export type RunDetail = {
  run: Run;
  steps: Step[];
  changes: Change[];
};

export type Flow = {
  name: string;
  schedule: string;
  default_schedule: string;
  running: boolean;
  last_run?: Run | null;
};

export type FlowChartStep = {
  id: string;
  title: string;
  description: string;
  when: string;
  prompt: string | null;
  overridden: boolean;
  back_to: string | null;
};

export type FlowChartStage = {
  id: string;
  title: string;
  note: string;
  steps: FlowChartStep[];
};

export type FlowChart = {
  flow: string;
  stages: FlowChartStage[];
};

export type PromptSummary = {
  name: string;
  flow: string | null;
  description: string;
  section: string;
  overridden: boolean;
  updated_at?: string | null;
};

export type Prompt = {
  name: string;
  flow: string | null;
  description: string;
  content: string;
  default: string;
  overridden: boolean;
  updated_at?: string | null;
  warnings: string[];
};

export type PromptVersion = {
  content: string | null;
  deleted: boolean;
  created_at: string;
  created_by: string;
};

export type ParamKind = "model" | "int" | "url" | "lines";

export type Param = {
  key: string;
  title: string;
  section: string;
  value: string;
  default: string;
  kind: ParamKind;
  description: string;
  overridden: boolean;
};

export type TokenStatus = {
  set: boolean;
  updated_at?: string | null;
};

export type Settings = {
  params: Param[];
  token: TokenStatus;
};

export type SyncPatterns = {
  include: string[];
  exclude: string[];
};

export type SyncRoot = {
  name: string;
  path: string;
  kind: "plain" | "claude";
  send: SyncPatterns;
  receive: SyncPatterns;
};

export type SyncLists = {
  conflict: "local" | "remote";
  roots: SyncRoot[];
};

export type SyncAccess = {
  id: string;
  created_at: string;
  rotated_at: string | null;
  revoked_at: string | null;
};

export type IssuedToken = {
  access: SyncAccess;
  token: string;
};

export type SyncMachine = {
  id: string;
  last_push: string | null;
  has_lists: boolean;
  lists?: SyncLists;
  sent: number;
  unused: number;
  unused_sample: string[];
  access: SyncAccess | null;
};

export type SyncMachines = {
  server: SyncPatterns;
  machines: SyncMachine[];
};

export type ChangeKind =
  "merged" | "moved" | "lifted" | "archived" | "rewritten" | "topics" | "facts" | "learned";

export type Change = {
  id: string;
  run_id: string;
  flow: string;
  kind: ChangeKind;
  reason: string;
  summary: string;
  paths: string[];
  commit_sha: string;
  created_at: string;
  undone_at?: string | null;
  undo_sha?: string | null;
};

export type FootprintProject = {
  key: string;
  notes_bytes: number;
  entries: number;
  sessions: number;
  start_context_avg: number;
  tokens_per_session: number;
};

export type FootprintRule = {
  path: string;
  name: string;
  bytes: number;
  applies_to?: string[];
};

export type FootprintGlobal = {
  instructions_bytes: number;
  rules_unconditional_bytes: number;
  rules_scoped_bytes: number;
  skills: number;
  unconditional_rules: FootprintRule[];
  scoped_rules: FootprintRule[];
};

export type Footprint = {
  generated_at: string;
  projects: FootprintProject[];
  global: FootprintGlobal;
  usage_window_days: number;
  usage_since: string;
};

export const NODE_KINDS = [
  "memory",
  "rule",
  "skill",
  "agent",
  "instructions",
  "topic",
  "project",
] as const;
export type NodeKind = (typeof NODE_KINDS)[number];

export type GraphNode = {
  id: string;
  kind: NodeKind;
  project: string;
  name: string;
  type: string;
  description: string;
  bytes: number;
  lines: number;
  last_commit: number;
  scoped: boolean;
  in_degree: number;
  out_degree: number;
  connections: number;
  broken_links: number;
  orphan: boolean;
  promotion_candidate: boolean;
  uses: number;
  last_used?: string;
  topics: string[];
  topic_ids: string[];
  members?: number;
  parent?: string;
  parent_id: string;
  depth: number;
  total: number;
  children: number;
};

export type EdgeKind =
  "link" | "topic" | "parent" | "project" | "related";
export type Provenance = "extracted" | "inferred";

export type GraphEdge = {
  source: string;
  target: string;
  kind: EdgeKind;
  provenance: Provenance;
  cross_project: boolean;
  ambiguous: boolean;
  reason?: string;
};

export type BrokenLink = {
  source: string;
  target: string;
};

export type Graph = {
  built_from: string;
  generated_at: string;
  nodes: GraphNode[];
  edges: GraphEdge[];
  broken_links: BrokenLink[];
};

export type NodeRef = {
  id: string;
  name: string;
  project: string;
  kind: NodeKind;
};

export type Hub = NodeRef & {
  in_degree: number;
  linking_projects: number;
  promotion_candidate: boolean;
};

export type GraphCounts = {
  nodes: number;
  edges: number;
  broken_links: number;
  orphans: number;
  promotion: number;
  forget_candidates: number;
  topics: number;
  untopiced: number;
  roots: number;
  max_depth: number;
};

export type TopicSummary = {
  id: string;
  slug: string;
  description: string;
  parent: string;
  members: number;
  depth: number;
  total: number;
  children: number;
};

export type UntopicedCount = {
  project: string;
  count: number;
};

export type GraphReport = {
  built_from: string;
  generated_at: string;
  counts: GraphCounts;
  hubs: Hub[];
  promotion_candidates: Hub[];
  orphans: NodeRef[];
  forget_candidates: NodeRef[];
  usage_since?: string;
  broken_links: BrokenLink[];
  topics: TopicSummary[];
  untopiced: UntopicedCount[];
};

export type SearchSort = "name" | "size" | "uses" | "connections" | "updated";

export type SearchQuery = {
  text?: string;
  project?: string;
  kinds?: NodeKind[];
  orphans?: boolean;
  broken?: boolean;
  sort?: SearchSort;
  limit?: number;
  offset?: number;
};

export type SearchResult = {
  total: number;
  projects: string[];
  nodes: GraphNode[];
};

export type HeldFile = {
  machine: string;
  path: string;
  reason: string;
};

export type Attention = {
  pending_proposals: number;
  pending_habit_suggestions: number;
  failed_runs: Run[];
  held_files: HeldFile[];
  machines_without_token: string[];
  broken_links: number;
  total: number;
};

export type OverviewFlow = {
  name: string;
  running: boolean;
  last_run: Run | null;
  next_run: string | null;
};

export type OverviewMachine = {
  name: string;
  last_push: string | null;
  conflict: string;
  active_token: boolean;
  held_files: number;
};

export type OverviewStore = {
  files: number;
  topics: number;
  projects: number;
  bytes: number;
  always_loaded_bytes: number;
};

export type Overview = {
  generated_at: string;
  attention: Attention;
  flows: OverviewFlow[];
  machines: OverviewMachine[];
  store: OverviewStore;
  latest_changes: Change[];
};

export type Neighbour = NodeRef & {
  edge_kind: EdgeKind;
  provenance: Provenance;
};

export type PageRef = {
  id: string;
  name: string;
  project: string;
  description: string;
};

export type PageRelation = PageRef & {
  reason: string;
};

export type TopicPage = {
  parent?: PageRef;
  related: PageRelation[];
  children: PageRef[];
  notes: PageRef[];
};

export type NodeDetail = {
  node: GraphNode;
  content: string;
  links_out: Neighbour[];
  links_in: Neighbour[];
  broken: string[];
  page?: TopicPage;
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const isStringOrNull = (value: unknown): value is string | null =>
  value === null || typeof value === "string";

const isOptionalString = (value: unknown): value is string | null | undefined =>
  value === undefined || isStringOrNull(value);

export const isStringArray = (value: unknown): value is string[] =>
  Array.isArray(value) && value.every((item) => typeof item === "string");

const isArrayOf = (
  value: unknown,
  guard: (item: unknown) => boolean,
): boolean => Array.isArray(value) && value.every(guard);

export const isProposalStatus = (value: unknown): value is ProposalStatus =>
  value === "pending" ||
  value === "approved" ||
  value === "applying" ||
  value === "applied" ||
  value === "rejected" ||
  value === "expired" ||
  value === "failed";

export const isProposalFile = (value: unknown): value is ProposalFile =>
  isRecord(value) &&
  typeof value.target_path === "string" &&
  typeof value.content === "string" &&
  (value.delete === undefined || typeof value.delete === "boolean") &&
  (value.note === undefined || typeof value.note === "string") &&
  (value.change === undefined || FILE_CHANGES.some((change) => change === value.change)) &&
  (value.diff === undefined || typeof value.diff === "string");

export const isProposalRecord = (value: unknown): value is ProposalRecord =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.source_flow === "string" &&
  typeof value.source_run === "string" &&
  typeof value.kind === "string" &&
  typeof value.name === "string" &&
  isProposalStatus(value.status) &&
  typeof value.created_at === "string" &&
  typeof value.updated_at === "string" &&
  isOptionalString(value.decided_at) &&
  isOptionalString(value.decided_by) &&
  isOptionalString(value.claimed_by) &&
  isOptionalString(value.claimed_until) &&
  isOptionalString(value.applied_sha) &&
  isOptionalString(value.error) &&
  (value.reason === undefined || typeof value.reason === "string") &&
  (value.files === null ||
    value.files === undefined ||
    isArrayOf(value.files, isProposalFile));

export const isProposal = (value: unknown): value is Proposal =>
  isRecord(value) &&
  typeof value.file_count === "number" &&
  typeof value.deleted_count === "number" &&
  isProposalRecord(value);

export const isProposalEvent = (value: unknown): value is ProposalEvent =>
  isRecord(value) &&
  typeof value.id === "number" &&
  typeof value.proposal_id === "string" &&
  isOptionalString(value.from_status) &&
  typeof value.to_status === "string" &&
  typeof value.actor === "string" &&
  isOptionalString(value.note) &&
  typeof value.at === "string";

export const isProposalList = (
  value: unknown,
): value is { proposals: Proposal[] } =>
  isRecord(value) && isArrayOf(value.proposals, isProposal);

export const isChatMessage = (value: unknown): value is ChatMessage =>
  isRecord(value) &&
  typeof value.id === "number" &&
  (value.role === "user" || value.role === "assistant") &&
  typeof value.content === "string";

export const isProposalDetail = (value: unknown): value is ProposalDetail =>
  isRecord(value) &&
  isProposalRecord(value.proposal) &&
  isArrayOf(value.events, isProposalEvent);

export const isDecideResult = (value: unknown): value is DecideResult =>
  isRecord(value) &&
  isProposalRecord(value.proposal) &&
  typeof value.apply_started === "boolean";

export const isChatReply = (value: unknown): value is { reply: string } =>
  isRecord(value) && typeof value.reply === "string";

export const isRevisionResult = (value: unknown): value is RevisionResult =>
  isRecord(value) && isProposalRecord(value.proposal) && isStringArray(value.applied);

const isRunStatus = (value: unknown): value is RunStatus =>
  value === "running" ||
  value === "succeeded" ||
  value === "failed" ||
  value === "partial" ||
  value === "interrupted";

const isStepStatus = (value: unknown): value is StepStatus =>
  value === "succeeded" ||
  value === "failed" ||
  value === "skipped" ||
  value === "lossy";

export const isRun = (value: unknown): value is Run =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.flow === "string" &&
  typeof value.trigger === "string" &&
  isRunStatus(value.status) &&
  typeof value.started_at === "string" &&
  isOptionalString(value.finished_at) &&
  isOptionalString(value.error) &&
  (value.summary === undefined ||
    value.summary === null ||
    isRecord(value.summary));

export const isStep = (value: unknown): value is Step =>
  isRecord(value) &&
  typeof value.id === "number" &&
  typeof value.run_id === "string" &&
  typeof value.step === "string" &&
  isStepStatus(value.status) &&
  typeof value.started_at === "string" &&
  typeof value.finished_at === "string" &&
  isOptionalString(value.error) &&
  isOptionalString(value.output_tail);

export const isRunList = (value: unknown): value is { runs: Run[] } =>
  isRecord(value) && isArrayOf(value.runs, isRun);

export const isRunDetail = (value: unknown): value is RunDetail =>
  isRecord(value) &&
  isRun(value.run) &&
  isArrayOf(value.steps, isStep) &&
  isArrayOf(value.changes, isChange);

export const isFlow = (value: unknown): value is Flow =>
  isRecord(value) &&
  typeof value.name === "string" &&
  typeof value.schedule === "string" &&
  typeof value.default_schedule === "string" &&
  typeof value.running === "boolean" &&
  (value.last_run === null ||
    value.last_run === undefined ||
    isRun(value.last_run));

export const isFlowList = (value: unknown): value is { flows: Flow[] } =>
  isRecord(value) && isArrayOf(value.flows, isFlow);

export const isFlowRunStarted = (value: unknown): value is { flow: string } =>
  isRecord(value) && typeof value.flow === "string";

const isFlowChartStep = (value: unknown): value is FlowChartStep =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.title === "string" &&
  typeof value.description === "string" &&
  typeof value.when === "string" &&
  isStringOrNull(value.prompt) &&
  typeof value.overridden === "boolean" &&
  isStringOrNull(value.back_to);

const isFlowChartStage = (value: unknown): value is FlowChartStage =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.title === "string" &&
  typeof value.note === "string" &&
  isArrayOf(value.steps, isFlowChartStep);

export const isFlowChart = (value: unknown): value is FlowChart =>
  isRecord(value) &&
  typeof value.flow === "string" &&
  isArrayOf(value.stages, isFlowChartStage);

const isPromptSummary = (value: unknown): value is PromptSummary =>
  isRecord(value) &&
  isStringOrNull(value.flow) &&
  typeof value.name === "string" &&
  typeof value.description === "string" &&
  typeof value.section === "string" &&
  typeof value.overridden === "boolean" &&
  isOptionalString(value.updated_at);

export const isPromptList = (
  value: unknown,
): value is { prompts: PromptSummary[] } =>
  isRecord(value) && isArrayOf(value.prompts, isPromptSummary);

export const isPrompt = (value: unknown): value is Prompt =>
  isRecord(value) &&
  isStringOrNull(value.flow) &&
  typeof value.description === "string" &&
  typeof value.name === "string" &&
  typeof value.content === "string" &&
  typeof value.default === "string" &&
  typeof value.overridden === "boolean" &&
  isOptionalString(value.updated_at) &&
  isStringArray(value.warnings);

const isPromptVersion = (value: unknown): value is PromptVersion =>
  isRecord(value) &&
  isStringOrNull(value.content) &&
  typeof value.deleted === "boolean" &&
  typeof value.created_at === "string" &&
  typeof value.created_by === "string";

export const isPromptHistory = (
  value: unknown,
): value is { versions: PromptVersion[] } =>
  isRecord(value) && isArrayOf(value.versions, isPromptVersion);

export const isParam = (value: unknown): value is Param =>
  isRecord(value) &&
  typeof value.key === "string" &&
  typeof value.title === "string" &&
  typeof value.section === "string" &&
  typeof value.value === "string" &&
  typeof value.default === "string" &&
  (value.kind === "model" ||
    value.kind === "int" ||
    value.kind === "url" ||
    value.kind === "lines") &&
  typeof value.description === "string" &&
  typeof value.overridden === "boolean";

export const isTokenStatus = (value: unknown): value is TokenStatus =>
  isRecord(value) &&
  typeof value.set === "boolean" &&
  isOptionalString(value.updated_at);

export const isSettings = (value: unknown): value is Settings =>
  isRecord(value) &&
  isArrayOf(value.params, isParam) &&
  isTokenStatus(value.token);

const isSyncPatterns = (value: unknown): value is SyncPatterns =>
  isRecord(value) &&
  isStringArray(value.include) &&
  isStringArray(value.exclude);

const isSyncRoot = (value: unknown): value is SyncRoot =>
  isRecord(value) &&
  typeof value.name === "string" &&
  typeof value.path === "string" &&
  (value.kind === "plain" || value.kind === "claude") &&
  isSyncPatterns(value.send) &&
  isSyncPatterns(value.receive);

const isSyncLists = (value: unknown): value is SyncLists =>
  isRecord(value) &&
  (value.conflict === "local" || value.conflict === "remote") &&
  isArrayOf(value.roots, isSyncRoot);

export const isSyncAccess = (value: unknown): value is SyncAccess =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.created_at === "string" &&
  isStringOrNull(value.rotated_at) &&
  isStringOrNull(value.revoked_at);

export const isIssuedToken = (value: unknown): value is IssuedToken =>
  isRecord(value) &&
  isSyncAccess(value.access) &&
  typeof value.token === "string";

const isSyncMachine = (value: unknown): value is SyncMachine =>
  isRecord(value) &&
  typeof value.id === "string" &&
  isStringOrNull(value.last_push) &&
  typeof value.has_lists === "boolean" &&
  (value.lists === undefined || isSyncLists(value.lists)) &&
  typeof value.sent === "number" &&
  typeof value.unused === "number" &&
  isStringArray(value.unused_sample) &&
  (value.access === null || isSyncAccess(value.access));

export const isSyncMachines = (value: unknown): value is SyncMachines =>
  isRecord(value) &&
  isSyncPatterns(value.server) &&
  isArrayOf(value.machines, isSyncMachine);

const isChangeKind = (value: unknown): value is ChangeKind =>
  value === "merged" ||
  value === "moved" ||
  value === "lifted" ||
  value === "archived" ||
  value === "rewritten" ||
  value === "topics" ||
  value === "facts" ||
  value === "learned";

export const isChange = (value: unknown): value is Change =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.run_id === "string" &&
  typeof value.flow === "string" &&
  isChangeKind(value.kind) &&
  typeof value.reason === "string" &&
  typeof value.summary === "string" &&
  isStringArray(value.paths) &&
  typeof value.commit_sha === "string" &&
  typeof value.created_at === "string" &&
  isOptionalString(value.undone_at) &&
  isOptionalString(value.undo_sha);

export const isChangeList = (value: unknown): value is { changes: Change[] } =>
  isRecord(value) && isArrayOf(value.changes, isChange);

const isFootprintProject = (value: unknown): value is FootprintProject =>
  isRecord(value) &&
  typeof value.key === "string" &&
  typeof value.notes_bytes === "number" &&
  typeof value.entries === "number" &&
  typeof value.sessions === "number" &&
  typeof value.start_context_avg === "number" &&
  typeof value.tokens_per_session === "number";

const isFootprintRule = (value: unknown): value is FootprintRule =>
  isRecord(value) &&
  typeof value.path === "string" &&
  typeof value.name === "string" &&
  typeof value.bytes === "number" &&
  (value.applies_to === undefined || isStringArray(value.applies_to));

const isFootprintGlobal = (value: unknown): value is FootprintGlobal =>
  isRecord(value) &&
  typeof value.instructions_bytes === "number" &&
  typeof value.rules_unconditional_bytes === "number" &&
  typeof value.rules_scoped_bytes === "number" &&
  typeof value.skills === "number" &&
  isArrayOf(value.unconditional_rules, isFootprintRule) &&
  isArrayOf(value.scoped_rules, isFootprintRule);

export const isFootprint = (value: unknown): value is Footprint =>
  isRecord(value) &&
  typeof value.generated_at === "string" &&
  isArrayOf(value.projects, isFootprintProject) &&
  isFootprintGlobal(value.global) &&
  typeof value.usage_window_days === "number" &&
  typeof value.usage_since === "string";

export const isNodeKind = (value: unknown): value is NodeKind =>
  NODE_KINDS.some((kind) => kind === value);

const isEdgeKind = (value: unknown): value is EdgeKind =>
  value === "link" ||
  value === "topic" ||
  value === "parent" ||
  value === "project" ||
  value === "related";

const isProvenance = (value: unknown): value is Provenance =>
  value === "extracted" || value === "inferred";

export const isGraphNode = (value: unknown): value is GraphNode =>
  isRecord(value) &&
  typeof value.id === "string" &&
  isNodeKind(value.kind) &&
  typeof value.project === "string" &&
  typeof value.name === "string" &&
  typeof value.type === "string" &&
  typeof value.description === "string" &&
  typeof value.bytes === "number" &&
  typeof value.lines === "number" &&
  typeof value.last_commit === "number" &&
  typeof value.scoped === "boolean" &&
  typeof value.in_degree === "number" &&
  typeof value.out_degree === "number" &&
  typeof value.connections === "number" &&
  typeof value.broken_links === "number" &&
  typeof value.orphan === "boolean" &&
  typeof value.promotion_candidate === "boolean" &&
  typeof value.uses === "number" &&
  (value.last_used === undefined || typeof value.last_used === "string") &&
  isStringArray(value.topics) &&
  isStringArray(value.topic_ids) &&
  (value.members === undefined || typeof value.members === "number") &&
  (value.parent === undefined || typeof value.parent === "string") &&
  typeof value.parent_id === "string" &&
  typeof value.depth === "number" &&
  typeof value.total === "number" &&
  typeof value.children === "number";

const isGraphEdge = (value: unknown): value is GraphEdge =>
  isRecord(value) &&
  typeof value.source === "string" &&
  typeof value.target === "string" &&
  isEdgeKind(value.kind) &&
  isProvenance(value.provenance) &&
  typeof value.cross_project === "boolean" &&
  typeof value.ambiguous === "boolean" &&
  (value.reason === undefined || typeof value.reason === "string");

const isBrokenLink = (value: unknown): value is BrokenLink =>
  isRecord(value) &&
  typeof value.source === "string" &&
  typeof value.target === "string";

export const isGraph = (value: unknown): value is Graph =>
  isRecord(value) &&
  typeof value.built_from === "string" &&
  typeof value.generated_at === "string" &&
  isArrayOf(value.nodes, isGraphNode) &&
  isArrayOf(value.edges, isGraphEdge) &&
  isArrayOf(value.broken_links, isBrokenLink);

const isNodeRef = (value: unknown): value is NodeRef =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.name === "string" &&
  typeof value.project === "string" &&
  isNodeKind(value.kind);

const isHub = (value: unknown): value is Hub =>
  isRecord(value) &&
  typeof value.in_degree === "number" &&
  typeof value.linking_projects === "number" &&
  typeof value.promotion_candidate === "boolean" &&
  isNodeRef(value);

const isNeighbour = (value: unknown): value is Neighbour =>
  isRecord(value) &&
  isEdgeKind(value.edge_kind) &&
  isProvenance(value.provenance) &&
  isNodeRef(value);

const isGraphCounts = (value: unknown): value is GraphCounts =>
  isRecord(value) &&
  typeof value.nodes === "number" &&
  typeof value.edges === "number" &&
  typeof value.broken_links === "number" &&
  typeof value.orphans === "number" &&
  typeof value.promotion === "number" &&
  typeof value.forget_candidates === "number" &&
  typeof value.topics === "number" &&
  typeof value.untopiced === "number" &&
  typeof value.roots === "number" &&
  typeof value.max_depth === "number";

const isTopicSummary = (value: unknown): value is TopicSummary =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.slug === "string" &&
  typeof value.description === "string" &&
  typeof value.parent === "string" &&
  typeof value.members === "number" &&
  typeof value.depth === "number" &&
  typeof value.total === "number" &&
  typeof value.children === "number";

const isUntopicedCount = (value: unknown): value is UntopicedCount =>
  isRecord(value) &&
  typeof value.project === "string" &&
  typeof value.count === "number";

export const isGraphReport = (value: unknown): value is GraphReport =>
  isRecord(value) &&
  typeof value.built_from === "string" &&
  typeof value.generated_at === "string" &&
  isGraphCounts(value.counts) &&
  isArrayOf(value.hubs, isHub) &&
  isArrayOf(value.promotion_candidates, isHub) &&
  isArrayOf(value.orphans, isNodeRef) &&
  isArrayOf(value.forget_candidates, isNodeRef) &&
  (value.usage_since === undefined || typeof value.usage_since === "string") &&
  isArrayOf(value.broken_links, isBrokenLink) &&
  isArrayOf(value.topics, isTopicSummary) &&
  isArrayOf(value.untopiced, isUntopicedCount);

const isPageRef = (value: unknown): value is PageRef =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.name === "string" &&
  typeof value.project === "string" &&
  typeof value.description === "string";

const isPageRelation = (value: unknown): value is PageRelation =>
  isRecord(value) && typeof value.reason === "string" && isPageRef(value);

const isTopicPage = (value: unknown): value is TopicPage =>
  isRecord(value) &&
  (value.parent === undefined || isPageRef(value.parent)) &&
  isArrayOf(value.related, isPageRelation) &&
  isArrayOf(value.children, isPageRef) &&
  isArrayOf(value.notes, isPageRef);

export const isNodeDetail = (value: unknown): value is NodeDetail =>
  isRecord(value) &&
  isGraphNode(value.node) &&
  typeof value.content === "string" &&
  isArrayOf(value.links_out, isNeighbour) &&
  isArrayOf(value.links_in, isNeighbour) &&
  isStringArray(value.broken) &&
  (value.page === undefined || isTopicPage(value.page));

export const isProblem = (
  value: unknown,
): value is { title?: string; detail?: string } =>
  isRecord(value) &&
  (value.title === undefined || typeof value.title === "string") &&
  (value.detail === undefined || typeof value.detail === "string");

const isLibraryKind = (value: unknown): value is LibraryKind =>
  value === "instructions" ||
  value === "rule" ||
  value === "skill" ||
  value === "skill-file" ||
  value === "agent" ||
  value === "other";

const isLibraryScope = (value: unknown): value is LibraryScope =>
  value === "always" || value === "paths" || value === "on-demand";

const isLibraryFile = (value: unknown): value is LibraryFile =>
  isRecord(value) &&
  typeof value.path === "string" &&
  isLibraryKind(value.kind) &&
  typeof value.name === "string" &&
  typeof value.description === "string" &&
  typeof value.bytes === "number" &&
  typeof value.lines === "number" &&
  isLibraryScope(value.scope) &&
  isStringArray(value.paths) &&
  typeof value.uses === "number" &&
  typeof value.pending_proposal === "boolean";

export const isLibrary = (value: unknown): value is Library =>
  isRecord(value) &&
  typeof value.always_loaded_bytes === "number" &&
  isArrayOf(value.files, isLibraryFile);

export const isLibraryContent = (value: unknown): value is LibraryContent =>
  isRecord(value) &&
  typeof value.path === "string" &&
  typeof value.content === "string" &&
  typeof value.sha256 === "string" &&
  isStringArray(value.siblings);

export const isLibraryRevision = (value: unknown): value is LibraryRevision =>
  isRecord(value) &&
  typeof value.content === "string" &&
  typeof value.base_sha256 === "string" &&
  typeof value.diff === "string";

export const isLibrarySaveResult = (
  value: unknown,
): value is { change: Change } => isRecord(value) && isChange(value.change);

export const isChangeDetail = (value: unknown): value is ChangeDetail =>
  isChange(value) && "diff" in value && typeof value.diff === "string";

export const isSearchResult = (value: unknown): value is SearchResult =>
  isRecord(value) &&
  typeof value.total === "number" &&
  isStringArray(value.projects) &&
  isArrayOf(value.nodes, isGraphNode);

const isHeldFile = (value: unknown): value is HeldFile =>
  isRecord(value) &&
  typeof value.machine === "string" &&
  typeof value.path === "string" &&
  typeof value.reason === "string";

const isAttention = (value: unknown): value is Attention =>
  isRecord(value) &&
  typeof value.pending_proposals === "number" &&
  typeof value.pending_habit_suggestions === "number" &&
  isArrayOf(value.failed_runs, isRun) &&
  isArrayOf(value.held_files, isHeldFile) &&
  isStringArray(value.machines_without_token) &&
  typeof value.broken_links === "number" &&
  typeof value.total === "number";

const isOverviewFlow = (value: unknown): value is OverviewFlow =>
  isRecord(value) &&
  typeof value.name === "string" &&
  typeof value.running === "boolean" &&
  (value.last_run === null || isRun(value.last_run)) &&
  isStringOrNull(value.next_run);

const isOverviewMachine = (value: unknown): value is OverviewMachine =>
  isRecord(value) &&
  typeof value.name === "string" &&
  isStringOrNull(value.last_push) &&
  typeof value.conflict === "string" &&
  typeof value.active_token === "boolean" &&
  typeof value.held_files === "number";

const isOverviewStore = (value: unknown): value is OverviewStore =>
  isRecord(value) &&
  typeof value.files === "number" &&
  typeof value.topics === "number" &&
  typeof value.projects === "number" &&
  typeof value.bytes === "number" &&
  typeof value.always_loaded_bytes === "number";

export const isOverview = (value: unknown): value is Overview =>
  isRecord(value) &&
  typeof value.generated_at === "string" &&
  isAttention(value.attention) &&
  isArrayOf(value.flows, isOverviewFlow) &&
  isArrayOf(value.machines, isOverviewMachine) &&
  isOverviewStore(value.store) &&
  isArrayOf(value.latest_changes, isChange);

export type Session = {
  logout_url: string;
};

export const isSession = (value: unknown): value is Session =>
  isRecord(value) && typeof value.logout_url === "string";

export type ExtractSession = {
  id: string;
  machine: string;
  project: string;
  session: string;
  tool: string;
  title: string;
  first_at: string;
  last_at: string;
  entries: number;
  subagents: number;
  bytes: number;
};

export type ExtractProject = {
  project: string;
  sessions: number;
  bytes: number;
};

export type ExtractList = {
  sessions: ExtractSession[];
  total: number;
  projects: ExtractProject[];
  machines: string[];
};

export type ExtractLog = {
  log: string;
  tool: string;
  title: string;
  first_at: string;
  last_at: string;
  entries: number;
  dropped: number;
  bytes: number;
};

export type ExtractDetail = ExtractSession & {
  logs: ExtractLog[];
};

export type ExtractEntryKind = "user" | "assistant" | "tool_call" | "tool_output";

export type ExtractEntry = {
  time: string;
  kind: ExtractEntryKind;
  tool?: string;
  text: string;
  cut?: number;
  failed?: boolean;
};

export type ExtractEntries = {
  entries: ExtractEntry[];
  total: number;
};

export type RepeatKind = "error" | "sequence";

export type RepeatCandidate = {
  id: string;
  kind: RepeatKind;
  pattern: string;
  example: string;
  count: number;
  sessions: number;
  projects: string[];
  machines: string[];
  first_at: string;
  last_at: string;
  dismissed: boolean;
};

export type RepeatList = {
  candidates: RepeatCandidate[];
  total: number;
  projects: string[];
  sessions_read: number;
  min_sessions: number;
};

export type RepeatPlace = {
  session_id: string;
  machine: string;
  project: string;
  log: string;
  entry: number;
  time: string;
  text: string;
  command: string;
};

export type RepeatDetail = RepeatCandidate & {
  places: RepeatPlace[];
};

const isRepeatCandidate = (value: unknown): value is RepeatCandidate =>
  isRecord(value) &&
  typeof value.id === "string" &&
  (value.kind === "error" || value.kind === "sequence") &&
  typeof value.pattern === "string" &&
  typeof value.example === "string" &&
  typeof value.count === "number" &&
  typeof value.sessions === "number" &&
  isStringArray(value.projects) &&
  isStringArray(value.machines) &&
  typeof value.first_at === "string" &&
  typeof value.last_at === "string" &&
  typeof value.dismissed === "boolean";

export const isRepeatList = (value: unknown): value is RepeatList =>
  isRecord(value) &&
  isArrayOf(value.candidates, isRepeatCandidate) &&
  typeof value.total === "number" &&
  isStringArray(value.projects) &&
  typeof value.sessions_read === "number" &&
  typeof value.min_sessions === "number";

const isRepeatPlace = (value: unknown): value is RepeatPlace =>
  isRecord(value) &&
  typeof value.session_id === "string" &&
  typeof value.machine === "string" &&
  typeof value.project === "string" &&
  typeof value.log === "string" &&
  typeof value.entry === "number" &&
  typeof value.time === "string" &&
  typeof value.text === "string" &&
  typeof value.command === "string";

export const isRepeatDetail = (value: unknown): value is RepeatDetail =>
  isRecord(value) && isArrayOf(value.places, isRepeatPlace) && isRepeatCandidate(value);

export const isExtractSession = (value: unknown): value is ExtractSession =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.machine === "string" &&
  typeof value.project === "string" &&
  typeof value.session === "string" &&
  typeof value.tool === "string" &&
  typeof value.title === "string" &&
  typeof value.first_at === "string" &&
  typeof value.last_at === "string" &&
  typeof value.entries === "number" &&
  typeof value.subagents === "number" &&
  typeof value.bytes === "number";

const isExtractProject = (value: unknown): value is ExtractProject =>
  isRecord(value) &&
  typeof value.project === "string" &&
  typeof value.sessions === "number" &&
  typeof value.bytes === "number";

export const isExtractList = (value: unknown): value is ExtractList =>
  isRecord(value) &&
  isArrayOf(value.sessions, isExtractSession) &&
  typeof value.total === "number" &&
  isArrayOf(value.projects, isExtractProject) &&
  isStringArray(value.machines);

const isExtractLog = (value: unknown): value is ExtractLog =>
  isRecord(value) &&
  typeof value.log === "string" &&
  typeof value.tool === "string" &&
  typeof value.title === "string" &&
  typeof value.first_at === "string" &&
  typeof value.last_at === "string" &&
  typeof value.entries === "number" &&
  typeof value.dropped === "number" &&
  typeof value.bytes === "number";

export const isExtractDetail = (value: unknown): value is ExtractDetail =>
  isRecord(value) && isArrayOf(value.logs, isExtractLog) && isExtractSession(value);

const isExtractEntry = (value: unknown): value is ExtractEntry =>
  isRecord(value) &&
  typeof value.time === "string" &&
  (value.kind === "user" ||
    value.kind === "assistant" ||
    value.kind === "tool_call" ||
    value.kind === "tool_output") &&
  (value.tool === undefined || typeof value.tool === "string") &&
  typeof value.text === "string" &&
  (value.cut === undefined || typeof value.cut === "number") &&
  (value.failed === undefined || typeof value.failed === "boolean");

export const isExtractEntries = (value: unknown): value is ExtractEntries =>
  isRecord(value) &&
  isArrayOf(value.entries, isExtractEntry) &&
  typeof value.total === "number";

export const isExtractDeleted = (value: unknown): value is { deleted: number } =>
  isRecord(value) && typeof value.deleted === "number";

export type Habit = {
  id: string;
  name: string;
  definition: string;
  signs: string[];
  not_this: string[];
  instead: string;
  position: number;
  updated_at: string;
};

export type HabitTrend = "better" | "worse" | "same" | "unknown";

export type ListedHabit = Habit & { trend: HabitTrend; cases: number };

export type HabitText = Pick<Habit, "name" | "definition" | "instead" | "signs" | "not_this">;

export type HabitWeek = {
  start: string;
  complete: boolean;
  messages: number;
  commands: number;
  commands_with_errors: number;
  commands_with_errors_per_100: number | null;
  corrections: number;
  without_habit: number;
  without_habit_per_100_messages: number | null;
  habits: { habit_id: string; cases: number; per_100_messages: number | null }[];
};

export type HabitList = {
  habits: ListedHabit[];
  weeks: HabitWeek[];
  without_habit: number;
};

export type HabitVerdict = "counted" | "not_correction";

export type HabitCase = {
  id: string;
  machine: string;
  project: string;
  session: string;
  session_id: string;
  at: string;
  asked: string;
  did: string;
  said: string;
  user: string;
  afterward: string;
  habit_id: string | null;
  second_habit_id: string | null;
  sorted_habit_id: string | null;
  verdict: HabitVerdict;
  created_at: string;
  decided_at: string | null;
};

export type HabitDecision = {
  habit_id: string | null;
  verdict: HabitVerdict;
};

export const isHabit = (value: unknown): value is Habit =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.name === "string" &&
  typeof value.definition === "string" &&
  typeof value.instead === "string" &&
  isStringArray(value.signs) &&
  isStringArray(value.not_this) &&
  typeof value.position === "number" &&
  typeof value.updated_at === "string";

const isHabitTrend = (value: unknown): value is HabitTrend =>
  value === "better" || value === "worse" || value === "same" || value === "unknown";

const isListedHabit = (value: unknown): value is ListedHabit =>
  isRecord(value) && isHabitTrend(value.trend) && typeof value.cases === "number" && isHabit(value);

const isNumberOrNull = (value: unknown): value is number | null =>
  value === null || typeof value === "number";

const isHabitCount = (value: unknown): value is HabitWeek["habits"][number] =>
  isRecord(value) &&
  typeof value.habit_id === "string" &&
  typeof value.cases === "number" &&
  isNumberOrNull(value.per_100_messages);

const isHabitWeek = (value: unknown): value is HabitWeek =>
  isRecord(value) &&
  typeof value.start === "string" &&
  typeof value.complete === "boolean" &&
  typeof value.messages === "number" &&
  typeof value.commands === "number" &&
  typeof value.commands_with_errors === "number" &&
  isNumberOrNull(value.commands_with_errors_per_100) &&
  typeof value.corrections === "number" &&
  typeof value.without_habit === "number" &&
  isNumberOrNull(value.without_habit_per_100_messages) &&
  isArrayOf(value.habits, isHabitCount);

export const isHabitList = (value: unknown): value is HabitList =>
  isRecord(value) &&
  typeof value.without_habit === "number" &&
  isArrayOf(value.habits, isListedHabit) &&
  isArrayOf(value.weeks, isHabitWeek);

export const isHabitCase = (value: unknown): value is HabitCase =>
  isRecord(value) &&
  typeof value.id === "string" &&
  typeof value.machine === "string" &&
  typeof value.project === "string" &&
  typeof value.session === "string" &&
  typeof value.session_id === "string" &&
  typeof value.at === "string" &&
  typeof value.asked === "string" &&
  typeof value.did === "string" &&
  typeof value.said === "string" &&
  typeof value.user === "string" &&
  typeof value.afterward === "string" &&
  isStringOrNull(value.habit_id) &&
  isStringOrNull(value.second_habit_id) &&
  isStringOrNull(value.sorted_habit_id) &&
  (value.verdict === "counted" || value.verdict === "not_correction") &&
  typeof value.created_at === "string" &&
  isStringOrNull(value.decided_at);

export const isHabitCaseList = (value: unknown): value is { cases: HabitCase[] } =>
  isRecord(value) && isArrayOf(value.cases, isHabitCase);

export type SuggestionKind = "new" | "definition";

export type SuggestionStatus = "pending" | "approved" | "rejected";

export type HabitSuggestion = HabitText & {
  id: string;
  kind: SuggestionKind;
  habit_id: string | null;
  reason: string;
  case_ids: string[];
  runs_found: number;
  status: SuggestionStatus;
  decided_reason: string;
  created_at: string;
  decided_at: string | null;
};

export type HabitSuggestionDetail = {
  suggestion: HabitSuggestion;
  habit: Habit | null;
  cases: HabitCase[];
  habit_changed: boolean;
};

export const isHabitSuggestion = (value: unknown): value is HabitSuggestion =>
  isRecord(value) &&
  typeof value.id === "string" &&
  (value.kind === "new" || value.kind === "definition") &&
  isStringOrNull(value.habit_id) &&
  typeof value.name === "string" &&
  typeof value.definition === "string" &&
  typeof value.instead === "string" &&
  isStringArray(value.signs) &&
  isStringArray(value.not_this) &&
  typeof value.reason === "string" &&
  isStringArray(value.case_ids) &&
  typeof value.runs_found === "number" &&
  (value.status === "pending" || value.status === "approved" || value.status === "rejected") &&
  typeof value.decided_reason === "string" &&
  typeof value.created_at === "string" &&
  isStringOrNull(value.decided_at);

export const isHabitSuggestionList = (value: unknown): value is { suggestions: HabitSuggestion[] } =>
  isRecord(value) && isArrayOf(value.suggestions, isHabitSuggestion);

export const isHabitSuggestionDetail = (value: unknown): value is HabitSuggestionDetail =>
  isRecord(value) &&
  isHabitSuggestion(value.suggestion) &&
  (value.habit === null || isHabit(value.habit)) &&
  isArrayOf(value.cases, isHabitCase) &&
  typeof value.habit_changed === "boolean";
