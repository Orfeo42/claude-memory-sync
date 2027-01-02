import { describe, expect, it } from "vitest";
import { makeRun } from "../testData";
import { stepName, summaryParts, triggerName } from "./labels";

describe("labels", () => {
  it("shows only non-zero counters in words", () => {
    const run = makeRun({ summary: { applied: 3, held: 2, rejected: 0, projects: 1, note: "ok" } });
    expect(summaryParts(run)).toEqual([
      "3 notes applied",
      "2 files held",
      "1 project checked",
    ]);
  });

  it("uses flow specific words and falls back to the key", () => {
    const run = makeRun({ flow: "proposal-apply", summary: { applied: 1, fix_bad_name: 2 } });
    expect(summaryParts(run)).toEqual(["1 proposal applied", "2 fix bad name"]);
  });

  it("says topics_linked counts links", () => {
    expect(summaryParts(makeRun({ summary: { topics_linked: 1 } }))).toEqual(["1 topic link added"]);
    expect(summaryParts(makeRun({ summary: { topics_linked: 2 } }))).toEqual(["2 topic links added"]);
  });

  it("words the counters of the lessons flow", () => {
    const summary = {
      batches_waiting: 1,
      learned: 2,
      lessons_dropped: 1,
      lessons_found: 4,
      lessons_known: 2,
      sessions: 1,
      sessions_unreadable: 2,
    };
    expect(summaryParts(makeRun({ flow: "lessons", summary }))).toEqual([
      "1 part waiting for the next run",
      "2 lessons saved",
      "1 lesson dropped",
      "4 lessons found",
      "2 lessons already known",
      "1 session read",
      "2 sessions could not be read",
    ]);
  });

  it("words a single unreadable session", () => {
    expect(summaryParts(makeRun({ flow: "lessons", summary: { sessions_unreadable: 1 } }))).toEqual([
      "1 session could not be read",
    ]);
  });

  it("words the counters of the habits flow", () => {
    const summary = {
      batches_waiting: 0,
      corrections_found: 2,
      corrections_without_habit: 1,
      messages_read: 40,
    };
    expect(summaryParts(makeRun({ flow: "habits", summary }))).toEqual([
      "2 corrections found",
      "1 correction without a habit",
      "40 messages read",
    ]);
  });

  it("names the steps of the habits flow", () => {
    expect(stepName("habits:3")).toEqual({
      name: "Count corrections",
      subject: "3",
      projectKey: null,
    });
  });

  it("words the counters and steps of the habit review", () => {
    const summary = {
      cases_left_out: 1,
      cases_moved: 1,
      cases_read: 112,
      definitions_suggested: 1,
      habits_suggested: 2,
      moved_left_out: 2,
    };
    expect(summaryParts(makeRun({ flow: "habits-review", summary }))).toEqual([
      "1 older case left out",
      "1 case you moved",
      "112 cases read",
      "1 better definition suggested",
      "2 new habits suggested",
      "2 older moved cases left out of the definition check",
    ]);
    expect(stepName("find:2")).toEqual({ name: "Look for missing habits", subject: "2", projectKey: null });
  });

  it("names the steps of the lessons flow", () => {
    expect(stepName("pick_sessions").name).toBe("Pick new sessions");
    expect(stepName("lessons:HOME-dev-app")).toEqual({
      name: "Learn from sessions",
      subject: "dev-app",
      projectKey: "HOME-dev-app",
    });
  });

  it("handles a missing summary", () => {
    expect(summaryParts(makeRun({ summary: null }))).toEqual([]);
  });

  it("names triggers and steps", () => {
    expect(triggerName("manual")).toBe("Started by hand");
    expect(stepName("ensure_work")).toEqual({ name: "Prepare the working copy", subject: null, projectKey: null });
    expect(stepName("judge:HOME-dev-app")).toEqual({
      name: "Review notes",
      subject: "dev-app",
      projectKey: "HOME-dev-app",
    });
    expect(stepName("topics:curate")).toEqual({
      name: "Curate topics",
      subject: null,
      projectKey: null,
    });
    expect(stepName("skills:merge:go")).toEqual({
      name: "Review skills",
      subject: "merge · go",
      projectKey: null,
    });
  });
});
