import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatDuration, groupByDay } from "./time";

describe("time", () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 3, 12, 0) });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it.each([
    [400, "under 1 s"],
    [12_000, "12 s"],
    [185_000, "3 min 5 s"],
    [3_840_000, "1 h 4 min"],
  ])("formats %i ms as %s", (elapsed, label) => {
    const start = new Date(2026, 10, 3, 8, 0);
    const end = new Date(start.getTime() + elapsed);
    expect(formatDuration(start.toISOString(), end.toISOString())).toBe(label);
  });

  it("says when a run is not finished", () => {
    expect(formatDuration("2026-11-03T08:00:00Z", null)).toBe("still running");
  });

  it("groups ordered times under day headings", () => {
    const times = [
      new Date(2026, 10, 3, 9, 0),
      new Date(2026, 10, 3, 1, 0),
      new Date(2026, 10, 2, 23, 0),
      new Date(2026, 9, 20, 10, 0),
      new Date(2025, 9, 20, 10, 0),
    ].map((date) => date.toISOString());
    expect(groupByDay(times)).toEqual([
      { label: "Today", start: 0, end: 2 },
      { label: "Yesterday", start: 2, end: 3 },
      { label: "Tuesday 20 October", start: 3, end: 4 },
      { label: "Monday, 20 October 2025", start: 4, end: 5 },
    ]);
  });
});
