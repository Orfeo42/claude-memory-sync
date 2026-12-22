import { describe, expect, it } from "vitest";
import { lineDiff } from "./lineDiff";

describe("lineDiff", () => {
  it("is empty for equal texts", () => {
    expect(lineDiff("a\nb", "a\nb")).toBe("");
  });

  it("marks removed and added lines with context", () => {
    expect(lineDiff("a\nb\nc", "a\nx\nc")).toBe("@@ -1 +1 @@\n a\n-b\n+x\n c");
  });

  it("splits far apart changes into hunks", () => {
    const before = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10";
    const after = "one\n2\n3\n4\n5\n6\n7\n8\n9\nten";
    expect(lineDiff(before, after)).toBe(
      "@@ -1 +1 @@\n-1\n+one\n 2\n 3\n 4\n@@ -7 +7 @@\n 7\n 8\n 9\n-10\n+ten",
    );
  });

  it("handles an empty side", () => {
    expect(lineDiff("", "a")).toBe("@@ -1 +1 @@\n+a");
    expect(lineDiff("a", "")).toBe("@@ -1 +1 @@\n-a");
  });
});
