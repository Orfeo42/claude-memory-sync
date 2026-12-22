import { describe, expect, it } from "vitest";
import { lineDiff } from "./lineDiff";

describe("lineDiff", () => {
  it("marks a changed line with its context", () => {
    expect(lineDiff("a\nb\nc", "a\nx\nc")).toBe("@@ line 1 @@\n a\n-b\n+x\n c");
  });

  it("returns nothing for equal texts", () => {
    expect(lineDiff("a\nb", "a\nb")).toBe("");
  });

  it("splits distant changes into hunks and keeps only nearby context", () => {
    const before = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"];
    const after = before.map((line) => (line === "1" || line === "12" ? `${line}!` : line));
    const result = lineDiff(before.join("\n"), after.join("\n"));
    expect(result.match(/@@/g)).toHaveLength(4);
    expect(result).toContain("@@ line 9 @@");
    expect(result).not.toContain(" 6");
  });

  it("shows added and removed lines", () => {
    expect(lineDiff("a", "a\nb")).toContain("+b");
    expect(lineDiff("a\nb", "a")).toContain("-b");
  });
});
