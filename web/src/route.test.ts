import { describe, expect, it } from "vitest";
import { knowledgeHref } from "./graphStyle";
import { parseRoute } from "./route";

describe("parseRoute", () => {
  it("defaults to proposals", () => {
    expect(parseRoute("")).toEqual({ tab: "proposals", id: null });
  });

  it("falls back to proposals for an unknown tab", () => {
    expect(parseRoute("#/nope")).toEqual({ tab: "proposals", id: null });
  });

  it("parses a proposals tab", () => {
    expect(parseRoute("#/proposals")).toEqual({ tab: "proposals", id: null });
  });

  it("round-trips a knowledge id containing slashes", () => {
    const id = "projects/HOME-alpha/memory/a.md";
    expect(parseRoute(knowledgeHref(id))).toEqual({ tab: "knowledge", id });
  });

  it("parses a library file path", () => {
    const path = "global/rules/go.md";
    expect(parseRoute(`#/library/${encodeURIComponent(path)}`)).toEqual({
      tab: "library",
      id: path,
    });
  });

  it("parses a tab", () => {
    expect(parseRoute("#/settings")).toEqual({ tab: "settings", id: null });
  });

  it("parses a tab with an id", () => {
    expect(parseRoute("#/runs/abc-1")).toEqual({ tab: "runs", id: "abc-1" });
  });

  it("decodes the id", () => {
    expect(parseRoute("#/prompts/a%20b")).toEqual({ tab: "prompts", id: "a b" });
  });

  it("ignores an undecodable id", () => {
    expect(parseRoute("#/prompts/%E0%A4%A")).toEqual({ tab: "prompts", id: null });
  });

  it("parses a graph node id", () => {
    expect(parseRoute("#/graph/projects%2Falpha%2Fa.md")).toEqual({
      tab: "graph",
      id: "projects/alpha/a.md",
    });
  });

  it("parses the changes tab", () => {
    expect(parseRoute("#/changes")).toEqual({ tab: "changes", id: null });
  });
});
