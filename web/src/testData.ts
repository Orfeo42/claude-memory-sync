import type {
  Change,
  ExtractDetail,
  ExtractEntry,
  ExtractList,
  ExtractLog,
  ExtractSession,
  RepeatCandidate,
  RepeatDetail,
  RepeatList,
  RepeatPlace,
  Flow,
  FlowChart,
  Habit,
  HabitCase,
  HabitList,
  HabitSuggestion,
  HabitWeek,
  ListedHabit,
  LibraryFile,
  Param,
  Prompt,
  PromptSummary,
  Proposal,
  ProposalDetail,
  Run,
  Step,
  SyncMachine,
} from "./types";

export const makeProposal = (overrides: Partial<Proposal> = {}): Proposal => ({
  id: "p1",
  source_flow: "dream",
  source_run: "r1",
  kind: "skill",
  name: "Deploy skill",
  status: "pending",
  created_at: "2026-11-01T10:00:00Z",
  updated_at: "2026-11-01T10:00:00Z",
  decided_at: null,
  decided_by: null,
  claimed_by: null,
  claimed_until: null,
  applied_sha: null,
  error: null,
  files: [{ target_path: "global/skills/deploy.md", content: "# Deploy steps" }],
  file_count: 1,
  deleted_count: 0,
  ...overrides,
});

export const makeMixedProposal = (): Proposal =>
  makeProposal({
    id: "p9",
    name: "Swap skills",
    reason: "Merge `beta` into `alpha`: both cover the same release procedure.",
    file_count: 2,
    deleted_count: 1,
    files: [
      {
        target_path: "global/skills/alpha/SKILL.md",
        content: "# Alpha steps",
        change: "changed",
        diff: "@@ -1 +1 @@\n-# Old steps\n+# Alpha steps\n",
      },
      {
        target_path: "global/skills/beta/SKILL.md",
        content: "",
        delete: true,
        note: "merged into `alpha`",
      },
    ],
  });

export const makeDetail = (
  overrides: Partial<Proposal> = {},
): ProposalDetail => ({
  proposal: makeProposal(overrides),
  events: [
    {
      id: 1,
      proposal_id: overrides.id ?? "p1",
      from_status: null,
      to_status: "pending",
      actor: "dream",
      note: null,
      at: "2026-11-01T10:00:00Z",
    },
  ],
});

export const makeRun = (overrides: Partial<Run> = {}): Run => ({
  id: "run-1",
  flow: "intake",
  trigger: "schedule",
  status: "succeeded",
  started_at: "2026-11-02T09:00:00Z",
  finished_at: "2026-11-02T09:01:00Z",
  error: null,
  summary: { clients: 3, note: "ok" },
  ...overrides,
});

export const makeStep = (overrides: Partial<Step> = {}): Step => ({
  id: 1,
  run_id: "run-1",
  step: "scan",
  status: "succeeded",
  started_at: "2026-11-02T09:00:00Z",
  finished_at: "2026-11-02T09:00:30Z",
  error: null,
  output_tail: null,
  ...overrides,
});

export const makeFlow = (overrides: Partial<Flow> = {}): Flow => ({
  name: "intake",
  schedule: "*/45 * * * *",
  default_schedule: "*/45 * * * *",
  running: false,
  last_run: makeRun(),
  ...overrides,
});

export const makePrompt = (overrides: Partial<Prompt> = {}): Prompt => ({
  name: "intake-judge",
  flow: "intake",
  description: "Judges intake.",
  content: "default text",
  default: "default text",
  overridden: false,
  updated_at: null,
  warnings: [],
  ...overrides,
});

export const makePromptSummary = (overrides: Partial<PromptSummary> = {}): PromptSummary => ({
  name: "library-chat",
  flow: null,
  description: "Chats about a file.",
  section: "Chat",
  overridden: false,
  updated_at: null,
  ...overrides,
});

export const makeFlowChart = (overrides: Partial<FlowChart> = {}): FlowChart => ({
  flow: "dream",
  stages: [
    {
      id: "review",
      title: "Review notes",
      note: "Reads every note.",
      steps: [
        {
          id: "collect",
          title: "Collect notes",
          description: "Gathers the notes.",
          when: "",
          prompt: null,
          overridden: false,
          back_to: null,
        },
        {
          id: "plan",
          title: "Plan changes",
          description: "Plans what to do.",
          when: "",
          prompt: "dream-plan",
          overridden: true,
          back_to: null,
        },
        {
          id: "check",
          title: "Check the plan",
          description: "Checks the plan.",
          when: "when the plan is rejected",
          prompt: null,
          overridden: false,
          back_to: "plan",
        },
      ],
    },
    { id: "rules", title: "Lift rules", note: "", steps: [] },
  ],
  ...overrides,
});

export const makeParam = (overrides: Partial<Param> = {}): Param => ({
  key: "synth_model",
  title: "Model",
  section: "General",
  value: "sonnet",
  default: "sonnet",
  kind: "model",
  description: "Model for synthesis",
  overridden: false,
  ...overrides,
});

export const makeChange = (overrides: Partial<Change> = {}): Change => ({
  id: "c1",
  run_id: "run-1",
  flow: "dream",
  kind: "merged",
  reason: "near-duplicate entries",
  summary: "Merged two deploy notes",
  paths: ["projects/alpha/memory/deploy.md"],
  commit_sha: "0123456789abcdef0123456789abcdef01234567",
  created_at: "2026-11-02T09:00:00Z",
  undone_at: null,
  undo_sha: null,
  ...overrides,
});

export const makeLibraryFile = (
  overrides: Partial<LibraryFile> = {},
): LibraryFile => ({
  path: "global/rules/go.md",
  kind: "rule",
  name: "go.md",
  description: "Go style",
  bytes: 512,
  lines: 20,
  scope: "always",
  paths: [],
  uses: 0,
  pending_proposal: false,
  ...overrides,
});

export const makeSyncMachine = (
  overrides: Partial<SyncMachine> = {},
): SyncMachine => ({
  id: "alpha-pc",
  last_push: "2026-11-20T09:30:00Z",
  has_lists: true,
  lists: {
    conflict: "local",
    roots: [
      {
        name: "claude",
        path: "~/.claude",
        kind: "claude",
        send: { include: ["global/skills"], exclude: [] },
        receive: { include: ["global/rules"], exclude: ["global/skills/.trash"] },
      },
    ],
  },
  sent: 12,
  unused: 0,
  unused_sample: [],
  access: null,
  ...overrides,
});

export const makeExtractSession = (overrides: Partial<ExtractSession> = {}): ExtractSession => ({
  id: "x1",
  machine: "alpha-pc",
  project: "HOME-alpha-project",
  session: "session-1",
  tool: "claude",
  title: "Fix the build",
  first_at: "2026-11-02T09:00:00Z",
  last_at: "2026-11-02T10:00:00Z",
  entries: 4,
  subagents: 0,
  bytes: 2048,
  ...overrides,
});

export const makeExtractList = (overrides: Partial<ExtractList> = {}): ExtractList => ({
  sessions: [makeExtractSession()],
  total: 1,
  projects: [{ project: "HOME-alpha-project", sessions: 3, bytes: 4096 }],
  machines: ["alpha-pc"],
  ...overrides,
});

export const makeExtractLog = (overrides: Partial<ExtractLog> = {}): ExtractLog => ({
  log: "main",
  tool: "claude",
  title: "",
  first_at: "2026-11-02T09:00:00Z",
  last_at: "2026-11-02T10:00:00Z",
  entries: 4,
  dropped: 0,
  bytes: 2048,
  ...overrides,
});

export const makeExtractDetail = (overrides: Partial<ExtractDetail> = {}): ExtractDetail => ({
  ...makeExtractSession(),
  logs: [makeExtractLog()],
  ...overrides,
});

export const makeExtractEntry = (overrides: Partial<ExtractEntry> = {}): ExtractEntry => ({
  time: "2026-11-02T09:00:00Z",
  kind: "user",
  text: "Please fix the build",
  ...overrides,
});

export const makeRepeatCandidate = (overrides: Partial<RepeatCandidate> = {}): RepeatCandidate => ({
  id: "r1",
  kind: "error",
  pattern: "make: *** [<path>] Error <n>",
  example: "make: *** [build] Error 2",
  count: 76,
  sessions: 20,
  projects: ["HOME-alpha-project", "HOME-beta-project"],
  machines: ["alpha-pc"],
  first_at: "2026-11-01T09:00:00Z",
  last_at: "2026-11-02T10:00:00Z",
  dismissed: false,
  ...overrides,
});

export const makeRepeatList = (overrides: Partial<RepeatList> = {}): RepeatList => ({
  candidates: [makeRepeatCandidate()],
  total: 1,
  projects: ["HOME-alpha-project"],
  sessions_read: 40,
  min_sessions: 3,
  ...overrides,
});

export const makeRepeatPlace = (overrides: Partial<RepeatPlace> = {}): RepeatPlace => ({
  session_id: "x1",
  machine: "alpha-pc",
  project: "HOME-alpha-project",
  log: "main",
  entry: 100,
  time: "2026-11-02T10:00:00Z",
  text: "make: *** [build] Error 2",
  command: "make build",
  ...overrides,
});

export const makeRepeatDetail = (overrides: Partial<RepeatDetail> = {}): RepeatDetail => ({
  ...makeRepeatCandidate(),
  places: [makeRepeatPlace()],
  ...overrides,
});

export const makeHabit = (overrides: Partial<Habit> = {}): Habit => ({
  id: "h1",
  name: "Guesses instead of reading",
  definition: "It states a fact it did not check.",
  instead: "Read the file first.",
  signs: ["No file was read"],
  not_this: ["A question to the user"],
  position: 1,
  updated_at: "2026-12-01T10:00:00Z",
  ...overrides,
});

export const makeListedHabit = (overrides: Partial<ListedHabit> = {}): ListedHabit => ({
  ...makeHabit(),
  trend: "unknown",
  cases: 4,
  ...overrides,
});

export const makeHabitWeek = (overrides: Partial<HabitWeek> = {}): HabitWeek => ({
  start: "2026-12-21",
  complete: true,
  messages: 200,
  commands: 400,
  commands_with_errors: 10,
  commands_with_errors_per_100: 2.5,
  corrections: 5,
  without_habit: 1,
  without_habit_per_100_messages: 0.5,
  habits: [{ habit_id: "h1", cases: 4, per_100_messages: 2 }],
  ...overrides,
});

export const makeHabitList = (overrides: Partial<HabitList> = {}): HabitList => ({
  habits: [makeListedHabit()],
  weeks: [makeHabitWeek()],
  without_habit: 1,
  ...overrides,
});

export const makeHabitCase = (overrides: Partial<HabitCase> = {}): HabitCase => ({
  id: "c1",
  machine: "alpha-pc",
  project: "HOME-alpha-project",
  session: "alpha-session",
  session_id: "x1",
  at: "2026-12-22T10:00:00Z",
  asked: "Fix the build",
  did: "make build",
  said: "It is fixed.",
  user: "You did not run it.",
  afterward: "It ran the build.",
  habit_id: "h1",
  second_habit_id: null,
  sorted_habit_id: null,
  verdict: "counted",
  created_at: "2026-12-23T02:00:00Z",
  decided_at: null,
  ...overrides,
});

export const makeHabitSuggestion = (overrides: Partial<HabitSuggestion> = {}): HabitSuggestion => ({
  id: "s1",
  kind: "new",
  habit_id: null,
  name: "Skips the tests",
  definition: "It changes code and runs no test.",
  instead: "Run the tests.",
  signs: ["No test command"],
  not_this: ["A text change"],
  reason: "It came up again.",
  case_ids: ["c1", "c2"],
  runs_found: 2,
  status: "pending",
  decided_reason: "",
  created_at: "2026-12-30T10:00:00Z",
  decided_at: null,
  ...overrides,
});
