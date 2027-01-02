import type { RepeatKind, Run } from "../types";
import { keyInWords, projectLabel } from "../ui/names";

type Forms = readonly [one: string, many: string];

const TRIGGERS: Partial<Record<string, string>> = {
  schedule: "On schedule",
  manual: "Started by hand",
  event: "Triggered by an event",
};

const COUNTERS: Partial<Record<string, Forms>> = {
  applied: ["note applied", "notes applied"],
  archived: ["note archived", "notes archived"],
  batches_waiting: ["part waiting for the next run", "parts waiting for the next run"],
  blocked: ["change blocked", "changes blocked"],
  cases_left_out: ["older case left out", "older cases left out"],
  cases_moved: ["case you moved", "cases you moved"],
  cases_read: ["case read", "cases read"],
  cleaned: ["file cleaned", "files cleaned"],
  commits: ["commit made", "commits made"],
  corrections_found: ["correction found", "corrections found"],
  corrections_without_habit: ["correction without a habit", "corrections without a habit"],
  dated: ["note date updated", "note dates updated"],
  definitions_suggested: ["better definition suggested", "better definitions suggested"],
  expired: ["proposal expired", "proposals expired"],
  facts: ["fact update", "fact updates"],
  facts_added: ["fact added", "facts added"],
  facts_blocked: ["fact blocked", "facts blocked"],
  facts_dropped: ["fact dropped", "facts dropped"],
  facts_lifted: ["fact lifted", "facts lifted"],
  facts_rejected: ["fact rejected", "facts rejected"],
  facts_replaced: ["fact replaced", "facts replaced"],
  facts_sourced: ["fact given a source", "facts given a source"],
  failed: ["item failed", "items failed"],
  habits_suggested: ["new habit suggested", "new habits suggested"],
  held: ["file held", "files held"],
  index_stubbed: ["index entry stubbed", "index entries stubbed"],
  learned: ["lesson saved", "lessons saved"],
  lessons_dropped: ["lesson dropped", "lessons dropped"],
  lessons_found: ["lesson found", "lessons found"],
  lessons_known: ["lesson already known", "lessons already known"],
  lifted: ["note lifted", "notes lifted"],
  lists_removed: ["file removed from sync", "files removed from sync"],
  lists_restored: ["file restored to sync", "files restored to sync"],
  lists_waiting: ["file waiting for sync lists", "files waiting for sync lists"],
  merged: ["merge", "merges"],
  messages_read: ["message read", "messages read"],
  moved: ["note moved", "notes moved"],
  moved_left_out: ["older moved case left out of the definition check", "older moved cases left out of the definition check"],
  notify_failed: ["notification failed", "notifications failed"],
  projects: ["project checked", "projects checked"],
  redacted: ["file redacted", "files redacted"],
  rejected: ["change rejected", "changes rejected"],
  repaired: ["file repaired", "files repaired"],
  rewritten: ["note rewritten", "notes rewritten"],
  rules_blocked: ["rule blocked", "rules blocked"],
  rules_covered: ["rule already covered", "rules already covered"],
  rules_fixed: ["rule fixed", "rules fixed"],
  rules_notes_archived: ["note archived into rules", "notes archived into rules"],
  rules_plan_retries: ["rule planning retry", "rule planning retries"],
  rules_rejected: ["rule rejected", "rules rejected"],
  rules_review: ["rule to review", "rules to review"],
  rules_waiting: ["rule waiting", "rules waiting"],
  rules_written: ["rule or skill written", "rules or skills written"],
  sessions: ["session read", "sessions read"],
  sessions_unreadable: ["session could not be read", "sessions could not be read"],
  skills_blocked: ["skill change blocked", "skill changes blocked"],
  skills_plan_retries: ["skill planning retry", "skill planning retries"],
  skills_proposed: ["skill change proposed", "skill changes proposed"],
  skills_rejected: ["skill change rejected", "skill changes rejected"],
  stopped: ["project stopped: too much to archive", "projects stopped: too much to archive"],
  topics: ["topic update", "topic updates"],
  topics_created: ["topic created", "topics created"],
  topics_linked: ["topic link added", "topic links added"],
  topics_merged: ["topic merged", "topics merged"],
  topics_rejected: ["topic change rejected", "topic changes rejected"],
  unchanged: ["unchanged note skipped", "unchanged notes skipped"],
};

const FLOW_COUNTERS: Partial<Record<string, Partial<Record<string, Forms>>>> = {
  "proposal-apply": {
    applied: ["proposal applied", "proposals applied"],
    failed: ["proposal failed", "proposals failed"],
  },
};

const STEPS: Partial<Record<string, string>> = {
  advance_facts_marker: "Remember where facts stopped",
  advance_marker: "Remember where this run stopped",
  advance_markers: "Remember where this run stopped",
  advance_rules_marker: "Remember where rules stopped",
  apply: "Apply approved proposals",
  cleanup: "Clean up",
  config_merge: "Merge configuration files",
  corpus_list: "List the notes",
  draft: "Draft",
  drop_archived: "Skip known notes",
  ensure_work: "Prepare the working copy",
  expire: "Expire old proposals",
  facts: "Collect facts",
  held: "Held files",
  links: "Update links",
  notify: "Send notification",
  pick_sessions: "Pick new sessions",
  project_keys: "Match project names",
  push: "Save to the store",
  refresh_topics: "Refresh topic pages",
  replay: "Replay earlier changes",
  report: "Report the results",
  scan: "Scan the machines",
  "skills:review": "Review skills",
  sync_lists: "Apply sync lists",
  sync_rules: "Read sync rules",
  "topics:curate": "Curate topics",
  "topics:rebuild": "Rebuild topics",
  unlink_archived: "Unlink archived notes",
};

const STEP_PREFIXES: Partial<Record<string, string>> = {
  condense: "Condense notes",
  distill: "Distil a lesson",
  dream: "Tidy notes",
  facts: "Collect facts",
  find: "Look for missing habits",
  habits: "Count corrections",
  judge: "Review notes",
  lessons: "Learn from sessions",
  rules: "Update rules",
  skills: "Review skills",
  topics: "Sort topics",
};

const PROJECT_STEPS: readonly string[] = ["condense", "dream", "judge", "lessons", "topics"];

export const REPEAT_KINDS: Record<RepeatKind, string> = {
  error: "Error",
  sequence: "Commands",
};

export const NO_HABIT = "none";
export const NOT_CORRECTIONS = "not-corrections";
export const NO_HABIT_NAME = "No habit fits";
export const NOT_CORRECTION_NAME = "Not a correction";

const spaced = (key: string): string => key.replaceAll("_", " ");

export const entryCount = (count: number): string =>
  count === 1 ? "1 entry" : `${String(count)} entries`;

export const triggerName = (trigger: string): string => TRIGGERS[trigger] ?? keyInWords(trigger);

export const stepName = (
  step: string,
): { name: string; subject: string | null; projectKey: string | null } => {
  const exact = STEPS[step];
  const colon = step.indexOf(":");
  if (exact !== undefined || colon < 0) {
    return { name: exact ?? keyInWords(step), subject: null, projectKey: null };
  }
  const prefix = step.slice(0, colon);
  const rest = step.slice(colon + 1);
  const name = STEP_PREFIXES[prefix] ?? keyInWords(prefix);
  if (PROJECT_STEPS.includes(prefix)) {
    return { name, subject: projectLabel(rest), projectKey: rest };
  }
  return { name, subject: rest.replaceAll(":", " · "), projectKey: null };
};

export const summaryParts = (run: Run): string[] =>
  Object.entries(run.summary ?? {}).flatMap(([key, value]) => {
    if (typeof value !== "number" || value === 0) {
      return [];
    }
    const forms = FLOW_COUNTERS[run.flow]?.[key] ?? COUNTERS[key];
    const label = forms === undefined ? spaced(key) : forms[value === 1 ? 0 : 1];
    return [`${String(value)} ${label}`];
  });
