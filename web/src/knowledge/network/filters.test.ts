import { describe, expect, it } from "vitest";
import { EMPTY_FILTER, isFiltered, toGraphFilter } from "./filters";

describe("filters", () => {
  it("knows when something is filtered", () => {
    expect(isFiltered(EMPTY_FILTER)).toBe(false);
    expect(isFiltered({ ...EMPTY_FILTER, broken: true })).toBe(true);
    expect(isFiltered({ ...EMPTY_FILTER, edgeKinds: ["link"] })).toBe(true);
    expect(isFiltered({ ...EMPTY_FILTER, kinds: ["rule"] })).toBe(true);
  });

  it("never asks for project nodes", () => {
    expect(toGraphFilter(EMPTY_FILTER)).toMatchObject({ projects: false, type: "" });
  });
});
