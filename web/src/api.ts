import {
  isChange,
  isChangeDetail,
  isChangeList,
  isChatReply,
  isDecideResult,
  isExtractDeleted,
  isExtractDetail,
  isExtractEntries,
  isExtractList,
  isFlow,
  isFlowChart,
  isFlowList,
  isFlowRunStarted,
  isFootprint,
  isGraph,
  isGraphReport,
  isHabit,
  isHabitCase,
  isHabitCaseList,
  isHabitList,
  isHabitSuggestion,
  isHabitSuggestionDetail,
  isHabitSuggestionList,
  isLibrary,
  isLibraryContent,
  isLibraryRevision,
  isLibrarySaveResult,
  isNodeDetail,
  isOverview,
  isParam,
  isProblem,
  isPrompt,
  isPromptHistory,
  isPromptList,
  isProposalDetail,
  isProposalList,
  isRepeatDetail,
  isRepeatList,
  isRevisionResult,
  isRunDetail,
  isRunList,
  isSearchResult,
  isSession,
  isSettings,
  isIssuedToken,
  isSyncMachines,
  isTokenStatus,
} from "./types";
import { checkSession } from "./session";
import type {
  Change,
  ChangeDetail,
  ChatTurn,
  DecideResult,
  EdgeKind,
  ExtractDetail,
  ExtractEntries,
  ExtractList,
  Flow,
  FlowChart,
  Footprint,
  Graph,
  GraphReport,
  Habit,
  HabitCase,
  HabitDecision,
  HabitList,
  HabitSuggestion,
  HabitSuggestionDetail,
  HabitText,
  HabitVerdict,
  Library,
  LibraryContent,
  LibraryRevision,
  Model,
  NodeDetail,
  NodeKind,
  Overview,
  Param,
  Prompt,
  PromptSummary,
  PromptVersion,
  Proposal,
  ProposalDetail,
  ProposalStatus,
  RepeatDetail,
  RepeatKind,
  RepeatList,
  RevisionResult,
  Run,
  RunDetail,
  SearchQuery,
  SearchResult,
  Session,
  Settings,
  IssuedToken,
  SuggestionStatus,
  SyncMachines,
  TokenStatus,
} from "./types";

export class ApiError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export const errorMessage = (error: unknown): string =>
  error instanceof Error ? error.message : "Unexpected error";

const NO_CONTENT = 204;
const UNAUTHORIZED = 401;
const SESSION_ENDED = "Your session has ended. Log in again in a new tab, then retry here: reloading loses unsaved changes.";

type Method = "GET" | "POST" | "PUT" | "DELETE";

const problemMessage = async (response: Response): Promise<string> => {
  const fallback = `Request failed (${String(response.status)})`;
  try {
    const body: unknown = await response.json();
    if (!isProblem(body)) {
      return fallback;
    }
    return body.detail ?? body.title ?? fallback;
  } catch {
    return fallback;
  }
};

const request = async (
  method: Method,
  path: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<unknown> => {
  const init: RequestInit = { method };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
    init.headers = { "Content-Type": "application/json" };
  }
  if (signal !== undefined) {
    init.signal = signal;
  }
  let response: Response;
  try {
    response = await fetch(`/api${path}`, init);
  } catch (error: unknown) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw error;
    }
    throw new ApiError("Network error: the server is unreachable", 0);
  }
  if (response.status === UNAUTHORIZED && (await checkSession()) === "blocked") {
    throw new ApiError(SESSION_ENDED, response.status);
  }
  if (!response.ok) {
    throw new ApiError(await problemMessage(response), response.status);
  }
  if (response.status === NO_CONTENT) {
    return null;
  }
  try {
    return await response.json();
  } catch {
    throw new ApiError("Malformed response from the server", response.status);
  }
};

const malformed = (what: string): ApiError =>
  new ApiError(`Malformed ${what} response from the server`, 502);

const enc = encodeURIComponent;

export const listProposals = async (
  status?: ProposalStatus,
  signal?: AbortSignal,
): Promise<Proposal[]> => {
  const suffix = status === undefined ? "" : `?status=${status}`;
  const data = await request("GET", `/proposals${suffix}`, undefined, signal);
  if (!isProposalList(data)) {
    throw malformed("proposals");
  }
  return data.proposals;
};

export const getProposal = async (
  id: string,
  signal?: AbortSignal,
): Promise<ProposalDetail> => {
  const data = await request("GET", `/proposals/${enc(id)}`, undefined, signal);
  if (!isProposalDetail(data)) {
    throw malformed("proposal");
  }
  return data;
};

export const decideProposal = async (
  id: string,
  decision: "approve" | "reject",
  reason: string,
): Promise<DecideResult> => {
  const body = reason === "" ? { decision } : { decision, reason };
  const data = await request("POST", `/proposals/${enc(id)}/decision`, body);
  if (!isDecideResult(data)) {
    throw malformed("decision");
  }
  return data;
};

export const retryProposal = async (id: string): Promise<DecideResult> => {
  const data = await request("POST", `/proposals/${enc(id)}/retry`);
  if (!isDecideResult(data)) {
    throw malformed("retry");
  }
  return data;
};

export const chatProposal = async (
  id: string,
  message: string,
  model: Model,
  history: readonly ChatTurn[],
): Promise<string> => {
  const data = await request("POST", `/proposals/${enc(id)}/chat`, {
    message,
    model,
    history,
  });
  if (!isChatReply(data)) {
    throw malformed("chat");
  }
  return data.reply;
};

export const applyRevision = async (
  id: string,
  reply: string,
): Promise<RevisionResult> => {
  const data = await request("POST", `/proposals/${enc(id)}/revision`, {
    reply,
  });
  if (!isRevisionResult(data)) {
    throw malformed("revision");
  }
  return data;
};

export const listFlows = async (signal?: AbortSignal): Promise<Flow[]> => {
  const data = await request("GET", "/flows", undefined, signal);
  if (!isFlowList(data)) {
    throw malformed("flows");
  }
  return data.flows;
};

export const getFlowChart = async (name: string, signal?: AbortSignal): Promise<FlowChart> => {
  const data = await request("GET", `/flows/${enc(name)}/chart`, undefined, signal);
  if (!isFlowChart(data)) {
    throw malformed("flow chart");
  }
  return data;
};

export const runFlow = async (name: string): Promise<void> => {
  const data = await request("POST", `/flows/${enc(name)}/run`);
  if (!isFlowRunStarted(data)) {
    throw malformed("flow run");
  }
};

export const setSchedule = async (
  name: string,
  cron: string,
): Promise<Flow> => {
  const data = await request("PUT", `/flows/${enc(name)}/schedule`, { cron });
  if (!isFlow(data)) {
    throw malformed("schedule");
  }
  return data;
};

export const resetSchedule = async (name: string): Promise<Flow> => {
  const data = await request("DELETE", `/flows/${enc(name)}/schedule`);
  if (!isFlow(data)) {
    throw malformed("schedule");
  }
  return data;
};

export type RunQuery = {
  flow?: string;
  status?: string;
  before?: string;
  limit?: number;
  hideIdle?: boolean;
};

export const listRuns = async (
  query: RunQuery,
  signal?: AbortSignal,
): Promise<Run[]> => {
  const params = new URLSearchParams();
  if (query.flow !== undefined) {
    params.set("flow", query.flow);
  }
  if (query.status !== undefined) {
    params.set("status", query.status);
  }
  if (query.before !== undefined) {
    params.set("before", query.before);
  }
  if (query.limit !== undefined) {
    params.set("limit", String(query.limit));
  }
  if (query.hideIdle === true) {
    params.set("hide_idle", "true");
  }
  const suffix = params.size === 0 ? "" : `?${params.toString()}`;
  const data = await request("GET", `/runs${suffix}`, undefined, signal);
  if (!isRunList(data)) {
    throw malformed("runs");
  }
  return data.runs;
};

export const getRun = async (
  id: string,
  signal?: AbortSignal,
): Promise<RunDetail> => {
  const data = await request("GET", `/runs/${enc(id)}`, undefined, signal);
  if (!isRunDetail(data)) {
    throw malformed("run");
  }
  return data;
};

export const listChatPrompts = async (
  signal?: AbortSignal,
): Promise<PromptSummary[]> => {
  const data = await request("GET", "/prompts?used_by=chat", undefined, signal);
  if (!isPromptList(data)) {
    throw malformed("prompts");
  }
  return data.prompts;
};

export const getPrompt = async (
  name: string,
  signal?: AbortSignal,
): Promise<Prompt> => {
  const data = await request("GET", `/prompts/${enc(name)}`, undefined, signal);
  if (!isPrompt(data)) {
    throw malformed("prompt");
  }
  return data;
};

export const savePrompt = async (
  name: string,
  content: string,
): Promise<Prompt> => {
  const data = await request("PUT", `/prompts/${enc(name)}`, { content });
  if (!isPrompt(data)) {
    throw malformed("prompt");
  }
  return data;
};

export const resetPrompt = async (name: string): Promise<Prompt> => {
  const data = await request("DELETE", `/prompts/${enc(name)}`);
  if (!isPrompt(data)) {
    throw malformed("prompt");
  }
  return data;
};

export const getPromptHistory = async (
  name: string,
  signal?: AbortSignal,
): Promise<PromptVersion[]> => {
  const data = await request(
    "GET",
    `/prompts/${enc(name)}/history`,
    undefined,
    signal,
  );
  if (!isPromptHistory(data)) {
    throw malformed("prompt history");
  }
  return data.versions;
};

export const getSession = async (signal?: AbortSignal): Promise<Session> => {
  const data = await request("GET", "/session", undefined, signal);
  if (!isSession(data)) {
    throw malformed("session");
  }
  return data;
};

export const getSettings = async (signal?: AbortSignal): Promise<Settings> => {
  const data = await request("GET", "/settings", undefined, signal);
  if (!isSettings(data)) {
    throw malformed("settings");
  }
  return data;
};

export const saveParam = async (key: string, value: string): Promise<Param> => {
  const data = await request("PUT", `/settings/params/${enc(key)}`, { value });
  if (!isParam(data)) {
    throw malformed("param");
  }
  return data;
};

export const resetParam = async (key: string): Promise<Param> => {
  const data = await request("DELETE", `/settings/params/${enc(key)}`);
  if (!isParam(data)) {
    throw malformed("param");
  }
  return data;
};

export const saveToken = async (token: string): Promise<TokenStatus> => {
  const data = await request("PUT", "/settings/token", { token });
  if (!isTokenStatus(data)) {
    throw malformed("token");
  }
  return data;
};

export const clearToken = async (): Promise<TokenStatus> => {
  const data = await request("DELETE", "/settings/token");
  if (!isTokenStatus(data)) {
    throw malformed("token");
  }
  return data;
};

export const getSyncMachines = async (
  signal?: AbortSignal,
): Promise<SyncMachines> => {
  const data = await request("GET", "/sync/machines", undefined, signal);
  if (!isSyncMachines(data)) {
    throw malformed("sync machines");
  }
  return data;
};

export const issueMachineToken = async (name: string): Promise<IssuedToken> => {
  const data = await request("POST", "/sync/machines/token", { name });
  if (!isIssuedToken(data)) {
    throw malformed("machine token");
  }
  return data;
};

export const revokeMachineAccess = async (id: string): Promise<void> => {
  await request("DELETE", `/sync/machines/access/${enc(id)}`);
};

export const getFootprint = async (signal?: AbortSignal): Promise<Footprint> => {
  const data = await request("GET", "/report/footprint", undefined, signal);
  if (!isFootprint(data)) {
    throw malformed("footprint");
  }
  return data;
};

export type GraphFilter = {
  project: string;
  kinds: NodeKind[];
  type: string;
  orphans: boolean;
  broken: boolean;
  projects: boolean;
  edgeKinds?: EdgeKind[];
};

export const getGraph = async (
  filter: GraphFilter,
  signal?: AbortSignal,
): Promise<Graph> => {
  const params = new URLSearchParams();
  if (filter.project !== "") {
    params.set("project", filter.project);
  }
  if (filter.kinds.length > 0) {
    params.set("kind", filter.kinds.join(","));
  }
  if (filter.type !== "") {
    params.set("type", filter.type);
  }
  if (filter.orphans) {
    params.set("orphans", "true");
  }
  if (filter.broken) {
    params.set("broken", "true");
  }
  if (filter.projects) {
    params.set("projects", "true");
  }
  if (filter.edgeKinds !== undefined && filter.edgeKinds.length > 0) {
    params.set("edge_kinds", filter.edgeKinds.join(","));
  }
  const suffix = params.size === 0 ? "" : `?${params.toString()}`;
  const data = await request("GET", `/graph${suffix}`, undefined, signal);
  if (!isGraph(data)) {
    throw malformed("graph");
  }
  return data;
};

export const getGraphReport = async (
  signal?: AbortSignal,
): Promise<GraphReport> => {
  const data = await request("GET", "/graph/report", undefined, signal);
  if (!isGraphReport(data)) {
    throw malformed("graph report");
  }
  return data;
};

export const getGraphNode = async (
  id: string,
  signal?: AbortSignal,
): Promise<NodeDetail> => {
  const data = await request(
    "GET",
    `/graph/node?id=${enc(id)}`,
    undefined,
    signal,
  );
  if (!isNodeDetail(data)) {
    throw malformed("graph node");
  }
  return data;
};

export const searchGraph = async (
  query: SearchQuery,
  signal?: AbortSignal,
): Promise<SearchResult> => {
  const data = await request("POST", "/graph/search", query, signal);
  if (!isSearchResult(data)) {
    throw malformed("graph search");
  }
  return data;
};

export const getNeighbourhood = async (
  id: string,
  depth: number,
  signal?: AbortSignal,
): Promise<Graph> => {
  const data = await request(
    "GET",
    `/graph/neighbourhood?id=${enc(id)}&depth=${String(depth)}`,
    undefined,
    signal,
  );
  if (!isGraph(data)) {
    throw malformed("graph neighbourhood");
  }
  return data;
};

export const getOverview = async (signal?: AbortSignal): Promise<Overview> => {
  const data = await request("GET", "/overview", undefined, signal);
  if (!isOverview(data)) {
    throw malformed("overview");
  }
  return data;
};

export type ChangeQuery = {
  runId?: string;
  flow?: string;
  undone?: boolean;
  before?: string;
  limit?: number;
};

export const listChanges = async (
  query: ChangeQuery,
  signal?: AbortSignal,
): Promise<Change[]> => {
  const params = new URLSearchParams();
  if (query.runId !== undefined) {
    params.set("run_id", query.runId);
  }
  if (query.flow !== undefined) {
    params.set("flow", query.flow);
  }
  if (query.undone !== undefined) {
    params.set("undone", String(query.undone));
  }
  if (query.before !== undefined) {
    params.set("before", query.before);
  }
  if (query.limit !== undefined) {
    params.set("limit", String(query.limit));
  }
  const suffix = params.size === 0 ? "" : `?${params.toString()}`;
  const data = await request("GET", `/changes${suffix}`, undefined, signal);
  if (!isChangeList(data)) {
    throw malformed("changes");
  }
  return data.changes;
};

export const undoChange = async (id: string): Promise<Change> => {
  const data = await request("POST", `/changes/${enc(id)}/undo`);
  if (!isChange(data)) {
    throw malformed("undo");
  }
  return data;
};

export const getChange = async (
  id: string,
  signal?: AbortSignal,
): Promise<ChangeDetail> => {
  const data = await request("GET", `/changes/${enc(id)}`, undefined, signal);
  if (!isChangeDetail(data)) {
    throw malformed("change");
  }
  return data;
};

export const getLibrary = async (signal?: AbortSignal): Promise<Library> => {
  const data = await request("GET", "/library", undefined, signal);
  if (!isLibrary(data)) {
    throw malformed("library");
  }
  return data;
};

export const getLibraryFile = async (
  path: string,
  signal?: AbortSignal,
): Promise<LibraryContent> => {
  const data = await request(
    "GET",
    `/library/file?path=${enc(path)}`,
    undefined,
    signal,
  );
  if (!isLibraryContent(data)) {
    throw malformed("library file");
  }
  return data;
};

export const chatLibraryFile = async (
  path: string,
  message: string,
  model: Model,
  history: readonly ChatTurn[],
): Promise<string> => {
  const data = await request("POST", "/library/chat", {
    path,
    message,
    model,
    history,
  });
  if (!isChatReply(data)) {
    throw malformed("chat");
  }
  return data.reply;
};

export const reviseLibraryFile = async (
  path: string,
  model: Model,
  history: readonly ChatTurn[],
): Promise<LibraryRevision> => {
  const data = await request("POST", "/library/revision", {
    path,
    model,
    history,
  });
  if (!isLibraryRevision(data)) {
    throw malformed("revision");
  }
  return data;
};

export const saveLibraryFile = async (
  path: string,
  content: string,
  baseSha256: string,
  reason?: string,
): Promise<Change> => {
  const body =
    reason === undefined
      ? { path, content, base_sha256: baseSha256 }
      : { path, content, base_sha256: baseSha256, reason };
  const data = await request("PUT", "/library/file", body);
  if (!isLibrarySaveResult(data)) {
    throw malformed("save");
  }
  return data.change;
};

export type ExtractQuery = {
  machine?: string;
  project?: string;
  offset: number;
  limit: number;
};

export const listExtracts = async (
  query: ExtractQuery,
  signal?: AbortSignal,
): Promise<ExtractList> => {
  const params = new URLSearchParams();
  if (query.machine !== undefined) {
    params.set("machine", query.machine);
  }
  if (query.project !== undefined) {
    params.set("project", query.project);
  }
  params.set("offset", String(query.offset));
  params.set("limit", String(query.limit));
  const data = await request("GET", `/extracts?${params.toString()}`, undefined, signal);
  if (!isExtractList(data)) {
    throw malformed("sessions");
  }
  return data;
};

export const getExtract = async (
  id: string,
  signal?: AbortSignal,
): Promise<ExtractDetail> => {
  const data = await request("GET", `/extracts/${enc(id)}`, undefined, signal);
  if (!isExtractDetail(data)) {
    throw malformed("session detail");
  }
  return data;
};

export type ExtractEntryQuery = {
  log: string;
  offset: number;
  limit: number;
};

export const listExtractEntries = async (
  id: string,
  query: ExtractEntryQuery,
  signal?: AbortSignal,
): Promise<ExtractEntries> => {
  const params = new URLSearchParams({
    log: query.log,
    offset: String(query.offset),
    limit: String(query.limit),
  });
  const data = await request(
    "GET",
    `/extracts/${enc(id)}/entries?${params.toString()}`,
    undefined,
    signal,
  );
  if (!isExtractEntries(data)) {
    throw malformed("session entries");
  }
  return data;
};

export const deleteExtract = async (id: string): Promise<void> => {
  await request("DELETE", `/extracts/${enc(id)}`);
};

export const deleteExtractProject = async (project: string): Promise<number> => {
  const data = await request("POST", "/extracts/delete-project", { project });
  if (!isExtractDeleted(data)) {
    throw malformed("delete");
  }
  return data.deleted;
};

export type RepeatQuery = {
  kind?: RepeatKind;
  project?: string;
  dismissed: boolean;
  offset: number;
  limit: number;
};

export const listRepeats = async (
  query: RepeatQuery,
  signal?: AbortSignal,
): Promise<RepeatList> => {
  const params = new URLSearchParams();
  if (query.kind !== undefined) {
    params.set("kind", query.kind);
  }
  if (query.project !== undefined) {
    params.set("project", query.project);
  }
  params.set("dismissed", String(query.dismissed));
  params.set("offset", String(query.offset));
  params.set("limit", String(query.limit));
  const data = await request("GET", `/repeats?${params.toString()}`, undefined, signal);
  if (!isRepeatList(data)) {
    throw malformed("repeats");
  }
  return data;
};

export const getRepeat = async (
  id: string,
  signal?: AbortSignal,
): Promise<RepeatDetail> => {
  const data = await request("GET", `/repeats/${enc(id)}`, undefined, signal);
  if (!isRepeatDetail(data)) {
    throw malformed("repeat detail");
  }
  return data;
};

export const dismissRepeat = async (id: string): Promise<void> => {
  await request("POST", `/repeats/${enc(id)}/dismiss`);
};

export const restoreRepeat = async (id: string): Promise<void> => {
  await request("POST", `/repeats/${enc(id)}/restore`);
};

export const listHabits = async (weeks: number, signal?: AbortSignal): Promise<HabitList> => {
  const data = await request("GET", `/habits?weeks=${String(weeks)}`, undefined, signal);
  if (!isHabitList(data)) {
    throw malformed("habits");
  }
  return data;
};

export const saveHabit = async (id: string, text: HabitText): Promise<Habit> => {
  const data = await request("PUT", `/habits/${enc(id)}`, text);
  if (!isHabit(data)) {
    throw malformed("habit");
  }
  return data;
};

export type HabitCaseQuery = {
  habitId?: string;
  noHabit?: boolean;
  verdict: HabitVerdict;
  before?: string;
  beforeId?: string;
  limit: number;
};

export const listHabitCases = async (
  query: HabitCaseQuery,
  signal?: AbortSignal,
): Promise<HabitCase[]> => {
  const params = new URLSearchParams();
  if (query.habitId !== undefined) {
    params.set("habit_id", query.habitId);
  }
  if (query.noHabit === true) {
    params.set("no_habit", "true");
  }
  params.set("verdict", query.verdict);
  if (query.before !== undefined) {
    params.set("before", query.before);
  }
  if (query.beforeId !== undefined) {
    params.set("before_id", query.beforeId);
  }
  params.set("limit", String(query.limit));
  const data = await request("GET", `/habit-cases?${params.toString()}`, undefined, signal);
  if (!isHabitCaseList(data)) {
    throw malformed("habit cases");
  }
  return data.cases;
};

export const deleteHabitCase = async (id: string): Promise<void> => {
  await request("DELETE", `/habit-cases/${enc(id)}`);
};

export const decideHabitCase = async (id: string, decision: HabitDecision): Promise<HabitCase> => {
  const data = await request("POST", `/habit-cases/${enc(id)}/decision`, decision);
  if (!isHabitCase(data)) {
    throw malformed("habit case");
  }
  return data;
};

export const listHabitSuggestions = async (
  status: SuggestionStatus | undefined,
  signal?: AbortSignal,
): Promise<HabitSuggestion[]> => {
  const query = status === undefined ? "" : `?status=${status}`;
  const data = await request("GET", `/habit-suggestions${query}`, undefined, signal);
  if (!isHabitSuggestionList(data)) {
    throw malformed("habit suggestions");
  }
  return data.suggestions;
};

export const getHabitSuggestion = async (
  id: string,
  signal?: AbortSignal,
): Promise<HabitSuggestionDetail> => {
  const data = await request("GET", `/habit-suggestions/${enc(id)}`, undefined, signal);
  if (!isHabitSuggestionDetail(data)) {
    throw malformed("habit suggestion");
  }
  return data;
};

export const decideHabitSuggestion = async (
  id: string,
  approve: boolean,
  text: HabitText | null,
  reason: string,
): Promise<HabitSuggestion> => {
  const data = await request("POST", `/habit-suggestions/${enc(id)}/decide`, { approve, text, reason });
  if (!isHabitSuggestion(data)) {
    throw malformed("habit suggestion decision");
  }
  return data;
};
