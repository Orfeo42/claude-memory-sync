import { describe, expect, it } from "vitest";
import { frameAround } from "./camera";

describe("frameAround", () => {
  const centre = { x: 0.5, y: 0.5 };

  it("centres on the node and fits its neighbours", () => {
    expect(frameAround(centre, [{ x: 0.6, y: 0.5 }])).toEqual({ x: 0.5, y: 0.5, ratio: expect.closeTo(0.3) as number });
  });

  it("stays within the zoom limits", () => {
    expect(frameAround(centre, []).ratio).toBe(0.12);
    expect(frameAround(centre, [{ x: 1, y: 1 }]).ratio).toBe(0.7);
  });
});
