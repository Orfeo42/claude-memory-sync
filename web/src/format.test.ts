import { describe, expect, it } from "vitest";
import { stripFrontmatter } from "./format";

describe("stripFrontmatter", () => {
  it("removes a leading frontmatter block", () => {
    expect(stripFrontmatter("---\nname: a\n---\n# Title")).toBe("# Title");
  });

  it("leaves text without frontmatter alone", () => {
    expect(stripFrontmatter("# Title\n---\nx")).toBe("# Title\n---\nx");
  });
});
