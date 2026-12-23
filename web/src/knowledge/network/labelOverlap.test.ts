import { describe, expect, it } from "vitest";
import { crowdedLabels } from "./labelOverlap";

const box = (id: string, left: number, middle: number): { id: string; left: number; middle: number; width: number; height: number } => ({
  id,
  left,
  middle,
  width: 100,
  height: 14,
});

describe("crowdedLabels", () => {
  it("keeps the earlier of two overlapping labels", () => {
    expect([...crowdedLabels([box("strong", 0, 0), box("weak", 50, 5)])]).toEqual(["weak"]);
  });

  it("keeps labels apart sideways or in height", () => {
    expect(crowdedLabels([box("a", 0, 0), box("b", 100, 0), box("c", 0, 14)]).size).toBe(0);
  });

  it("ignores labels that are already dropped", () => {
    expect([...crowdedLabels([box("a", 0, 0), box("b", 90, 0), box("c", 180, 0)])]).toEqual(["b"]);
  });
});
