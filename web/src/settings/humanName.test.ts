import { describe, expect, it } from "vitest";
import { humanName } from "./humanName";

describe("humanName", () => {
  it("turns a kebab or snake name into words", () => {
    expect(humanName("proposal-apply")).toBe("Proposal apply");
    expect(humanName("dream_facts")).toBe("Dream facts");
  });
});
