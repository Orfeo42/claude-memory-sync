import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { buildNetwork } from "./buildGraph";
import type { NetworkGraph } from "./buildGraph";
import { sampleGraph } from "./fixtures";
import { PHASE_TIME_LIMIT_MS, PHASES, runLayout, stretchToAspect } from "./layout";

const layouts = vi.hoisted(() => ({
  made: [] as { start: ReturnType<typeof vi.fn>; stop: ReturnType<typeof vi.fn>; kill: ReturnType<typeof vi.fn> }[],
}));

vi.mock("graphology-layout-forceatlas2/worker", () => ({
  default: class {
    start = vi.fn();
    stop = vi.fn();
    kill = vi.fn();

    constructor() {
      layouts.made.push(this);
    }
  },
}));

const step = (graph: NetworkGraph, times: number): void => {
  for (let index = 0; index < times; index += 1) {
    graph.updateEachNodeAttributes((_id, attributes) => attributes);
  }
};

describe("runLayout", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    layouts.made.length = 0;
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("runs each phase for a fixed number of iterations, then reports", () => {
    const { graph } = buildNetwork(sampleGraph());
    const settled = vi.fn();
    runLayout(graph, settled);
    PHASES.forEach((phase, index) => {
      vi.advanceTimersByTime(0);
      expect(layouts.made).toHaveLength(index + 1);
      step(graph, phase.iterations);
      vi.advanceTimersByTime(0);
      expect(layouts.made[index]?.kill).toHaveBeenCalled();
    });
    expect(settled).toHaveBeenCalledOnce();
  });

  it("gives up on a phase after the time limit", () => {
    const { graph } = buildNetwork(sampleGraph());
    const settled = vi.fn();
    runLayout(graph, settled);
    vi.advanceTimersByTime(PHASES.length * (PHASE_TIME_LIMIT_MS + 1));
    expect(settled).toHaveBeenCalledOnce();
  });

  it("stops for good when cancelled", () => {
    const { graph } = buildNetwork(sampleGraph());
    const settled = vi.fn();
    const cancel = runLayout(graph, settled);
    vi.advanceTimersByTime(0);
    cancel();
    vi.advanceTimersByTime(PHASES.length * (PHASE_TIME_LIMIT_MS + 1));
    expect(layouts.made[0]?.kill).toHaveBeenCalled();
    expect(settled).not.toHaveBeenCalled();
  });
});

describe("stretchToAspect", () => {
  const width = (graph: NetworkGraph): number => {
    const xs = graph.mapNodes((_id, attributes) => attributes.x);
    return Math.max(...xs) - Math.min(...xs);
  };

  it("widens toward the canvas shape within a limit", () => {
    const { graph } = buildNetwork(sampleGraph());
    const before = width(graph);
    stretchToAspect(graph, 1000);
    expect(width(graph)).toBeCloseTo(before * 1.8);
  });

  it("leaves the positions alone for a canvas without a size", () => {
    const { graph } = buildNetwork(sampleGraph());
    const before = width(graph);
    stretchToAspect(graph, Number.NaN);
    expect(width(graph)).toBe(before);
  });
});
