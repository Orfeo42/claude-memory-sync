import { describe, expect, it } from "vitest";
import { textDiff } from "./textDiff";

const LINES = 2000;

const numbered = (prefix: string): string =>
  Array.from({ length: LINES }, (_, index) => `${prefix} ${String(index)}`).join("\n");

describe("textDiff", () => {
  it("is empty for equal texts", () => {
    expect(textDiff("a\nb", "a\nb")).toBe("");
  });

  it("marks removed and added lines with context and no file header", () => {
    expect(textDiff("a\nb\nc", "a\nx\nc")).toBe("@@ -1,3 +1,3 @@\n a\n-b\n+x\n c");
  });

  it("keeps three lines of context and splits distant changes", () => {
    const before = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"];
    const after = before.map((line) => (line === "1" || line === "12" ? `${line}!` : line));
    const result = textDiff(before.join("\n"), after.join("\n"));
    expect(result.match(/^@@/gm)).toHaveLength(2);
    expect(result).toContain("\n 4\n");
    expect(result).not.toContain(" 5");
  });

  it("does not report the missing final newline when other lines changed", () => {
    expect(textDiff("a", "a\nb")).toBe("@@ -1,1 +1,2 @@\n a\n+b");
  });

  it("shows a change of the final newline alone", () => {
    expect(textDiff("a", "a\n")).toContain("No newline at end of file");
  });

  it("handles an empty side", () => {
    expect(textDiff("", "a")).toContain("\n+a");
    expect(textDiff("a", "")).toContain("\n-a");
  });

  it("falls back to a full replacement for unrelated long texts", () => {
    const lines = textDiff(numbered("old"), numbered("new")).split("\n");
    expect(lines[0]).toBe("@@ -1,2000 +1,2000 @@");
    expect(lines).toHaveLength(1 + 2 * LINES);
    expect(lines[1]).toBe("-old 0");
    expect(lines.at(-1)).toBe("+new 1999");
  });
});
