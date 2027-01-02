import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { hrefFor, parseRoute, useRoute } from "./route";
import type { Route } from "./route";

const ROUTES: [string, Route][] = [
  ["#/overview", { section: "overview" }],
  ["#/inbox", { section: "inbox", id: null }],
  ["#/inbox/p1", { section: "inbox", id: "p1" }],
  ["#/inbox/habits/s%2F1", { section: "inbox", id: "s/1", habit: true }],
  ["#/knowledge/files", { section: "knowledge", page: "files", path: null }],
  [
    "#/knowledge/files/global%2Frules%2Fgo.md",
    { section: "knowledge", page: "files", path: "global/rules/go.md" },
  ],
  ["#/knowledge/network", { section: "knowledge", page: "network", id: null }],
  [
    "#/knowledge/network/topics%2Ftesting.md",
    { section: "knowledge", page: "network", id: "topics/testing.md" },
  ],
  ["#/knowledge/insights", { section: "knowledge", page: "insights" }],
  ["#/knowledge/cost", { section: "knowledge", page: "cost" }],
  ["#/activity", { section: "activity", view: "runs", id: null }],
  ["#/activity/run-1", { section: "activity", view: "runs", id: "run-1" }],
  ["#/activity/sessions", { section: "activity", view: "sessions", id: null }],
  ["#/activity/sessions/s%2F1", { section: "activity", view: "sessions", id: "s/1" }],
  [
    "#/activity/sessions/s%2F1/agent%201/0",
    { section: "activity", view: "sessions", id: "s/1", place: { log: "agent 1", entry: 0 } },
  ],
  ["#/activity/repeated", { section: "activity", view: "repeated", id: null }],
  ["#/activity/repeated/r%2F1", { section: "activity", view: "repeated", id: "r/1" }],
  ["#/activity/habits", { section: "activity", view: "habits", id: null }],
  ["#/activity/habits/h%2F1", { section: "activity", view: "habits", id: "h/1" }],
  ["#/activity/habits/none", { section: "activity", view: "habits", id: "none" }],
  [
    "#/activity/habits/not-corrections",
    { section: "activity", view: "habits", id: "not-corrections" },
  ],
  ["#/settings/general", { section: "settings", page: "general" }],
  ["#/settings/flows", { section: "settings", page: "flows", flow: null }],
  ["#/settings/flows/dream", { section: "settings", page: "flows", flow: "dream" }],
  ["#/settings/machines", { section: "settings", page: "machines" }],
  ["#/settings/prompts/a%20b", { section: "settings", page: "prompts", name: "a b" }],
];

const LEGACY: [string, string][] = [
  ["#/proposals", "#/inbox"],
  ["#/inbox/habits", "#/inbox"],
  ["#/library", "#/knowledge/files"],
  ["#/library/global%2Frules%2Fgo.md", "#/knowledge/files/global%2Frules%2Fgo.md"],
  ["#/knowledge", "#/knowledge/files"],
  ["#/knowledge/topics%2Funit-tests.md", "#/knowledge/network/topics%2Funit-tests.md"],
  ["#/graph", "#/knowledge/network"],
  ["#/graph/projects%2Falpha%2Fa.md", "#/knowledge/network/projects%2Falpha%2Fa.md"],
  ["#/footprint", "#/knowledge/cost"],
  ["#/runs", "#/activity"],
  ["#/runs/run-1", "#/activity/run-1"],
  ["#/changes", "#/activity"],
  ["#/prompts", "#/settings/flows"],
  ["#/settings/prompts", "#/settings/flows"],
  ["#/settings/schedules", "#/settings/flows"],
  ["#/prompts/intake-judge", "#/settings/prompts/intake-judge"],
  ["#/settings", "#/settings/general"],
  ["#/nope", "#/overview"],
];

afterEach(() => {
  window.location.hash = "";
});

describe("route", () => {
  it("defaults to the overview", () => {
    expect(parseRoute("")).toEqual({ section: "overview" });
  });

  it.each(ROUTES)("parses and builds %s", (hash, route) => {
    expect(parseRoute(hash)).toEqual(route);
    expect(hrefFor(route)).toBe(hash);
  });

  it.each(LEGACY)("maps %s to %s", (legacy, current) => {
    expect(hrefFor(parseRoute(legacy))).toBe(current);
  });

  it("ignores an undecodable part", () => {
    expect(parseRoute("#/settings/prompts/%E0%A4%A")).toEqual({
      section: "settings",
      page: "flows",
      flow: null,
    });
  });

  it.each([
    "#/activity/sessions/x1/main",
    "#/activity/sessions/x1/main/-1",
    "#/activity/sessions/x1/main/1.5",
    "#/activity/sessions/x1/main/last",
    "#/activity/sessions/x1//3",
    "#/activity/sessions/x1/%E0%A4%A/3",
    "#/activity/sessions/x1/main/3/more",
  ])("opens the session without a place for %s", (hash) => {
    expect(hrefFor(parseRoute(hash))).toBe("#/activity/sessions/x1");
  });

  it("replaces an old hash without adding a history entry", async () => {
    window.location.hash = "#/runs/run-1";
    const length = window.history.length;
    const { result } = renderHook(() => useRoute());
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(window.location.hash).toBe("#/activity/run-1");
    expect(window.history.length).toBe(length);
    expect(result.current).toEqual({ section: "activity", view: "runs", id: "run-1" });
  });

  it("follows hash changes", () => {
    const { result } = renderHook(() => useRoute());
    act(() => {
      window.location.hash = "#/inbox";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    expect(result.current).toEqual({ section: "inbox", id: null });
  });
});
