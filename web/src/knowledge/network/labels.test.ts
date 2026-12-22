import { describe, expect, it } from "vitest";
import { projectLabel } from "./labels";

describe("projectLabel", () => {
  it("names global, home and nested projects", () => {
    expect(projectLabel("")).toBe("Global");
    expect(projectLabel("HOME")).toBe("Home");
    expect(projectLabel("HOME-sviluppo-x")).toBe("sviluppo-x");
    expect(projectLabel("other")).toBe("other");
  });
});
