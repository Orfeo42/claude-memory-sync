import { describe, expect, it } from "vitest";
import { flowDescription, flowName, keyInWords, projectLabel } from "./names";

describe("names", () => {
  it("turns a kebab or snake key into words", () => {
    expect(keyInWords("proposal-apply")).toBe("Proposal apply");
    expect(keyInWords("dream_facts")).toBe("Dream facts");
  });

  it("names and describes known flows", () => {
    expect(flowName("proposal-apply")).toBe("Apply proposals");
    expect(flowDescription("intake")).toBe("Takes in what the machines send and keeps what is new.");
  });

  it("names and describes the lessons flow", () => {
    expect(flowName("lessons")).toBe("Lessons");
    expect(flowDescription("lessons")).toBe(
      "Reads new work sessions and saves lasting lessons as notes.",
    );
  });

  it("falls back to the key in words for an unknown flow", () => {
    expect(flowName("new_flow")).toBe("New flow");
    expect(flowDescription("new_flow")).toBe("");
  });

  it("shortens project keys", () => {
    expect(projectLabel("")).toBe("Global");
    expect(projectLabel("/global")).toBe("Global");
    expect(projectLabel("HOME")).toBe("Home");
    expect(projectLabel("HOME-alpha-project")).toBe("alpha-project");
    expect(projectLabel("x-HOME-y")).toBe("x-HOME-y");
  });
});
