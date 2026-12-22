import { describe, expect, it } from "vitest";
import { makeRun } from "../testData";
import { flowName, stepName, summaryParts, triggerName } from "./labels";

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

  it("handles a missing summary", () => {
    expect(summaryParts(makeRun({ summary: null }))).toEqual([]);
  });

  it("names flows, triggers and steps", () => {
    expect(flowName("proposal-apply")).toBe("Apply proposals");
    expect(flowName("new_flow")).toBe("new flow");
    expect(triggerName("manual")).toBe("Started by hand");
    expect(stepName("ensure_work")).toEqual({ name: "Prepare the working copy", subject: null });
    expect(stepName("judge:HOME")).toEqual({ name: "Review notes", subject: "HOME" });
    expect(stepName("topics:curate")).toEqual({ name: "Curate topics", subject: null });
    expect(stepName("skills:merge:go")).toEqual({ name: "Review skills", subject: "merge · go" });
  });
});
