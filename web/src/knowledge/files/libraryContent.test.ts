import { describe, expect, it } from "vitest";
import { isLibraryContent } from "../../types";

const base = { path: "p", content: "c", sha256: "s" };

describe("library file siblings", () => {
  it("accepts a list of paths", () => {
    expect(isLibraryContent({ ...base, siblings: ["a"] })).toBe(true);
  });

  it("accepts an absent list from a server that does not send it yet", () => {
    expect(isLibraryContent(base)).toBe(true);
  });

  it("rejects a null list", () => {
    expect(isLibraryContent({ ...base, siblings: null })).toBe(false);
  });
});
