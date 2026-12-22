import FA2Layout from "graphology-layout-forceatlas2/worker";
import type { ForceAtlas2Settings } from "graphology-layout-forceatlas2";
import type { NetworkGraph } from "./buildGraph";

type Phase = {
  iterations: number;
  settings: ForceAtlas2Settings;
  avoidOverlap: boolean;
};

const SPREAD: ForceAtlas2Settings = {
  linLogMode: false,
  adjustSizes: false,
  edgeWeightInfluence: 1,
  scalingRatio: 20,
  gravity: 0.05,
  strongGravityMode: true,
  slowDown: 2,
  barnesHutOptimize: true,
};

export const PHASES: readonly Phase[] = [
  { iterations: 2000, settings: SPREAD, avoidOverlap: false },
  {
    iterations: 600,
    settings: { ...SPREAD, adjustSizes: true, barnesHutOptimize: false, slowDown: 10 },
    avoidOverlap: true,
  },
];

export const PHASE_TIME_LIMIT_MS = 8000;

const REFERENCE_WIDTH = 900;
const REFERENCE_HEIGHT = 650;
const MAX_STRETCH = 1.8;

const extent = (graph: NetworkGraph): { width: number; height: number } => {
  const xs = graph.mapNodes((_id, attributes) => attributes.x);
  const ys = graph.mapNodes((_id, attributes) => attributes.y);
  return { width: Math.max(...xs) - Math.min(...xs), height: Math.max(...ys) - Math.min(...ys) };
};

const growToLayoutUnits = (graph: NetworkGraph): void => {
  const { width, height } = extent(graph);
  const unit = Math.max(width / REFERENCE_WIDTH, height / REFERENCE_HEIGHT);
  graph.updateEachNodeAttributes((_id, attributes) => ({ ...attributes, size: attributes.size * unit }));
};

export const stretchToAspect = (graph: NetworkGraph, aspect: number): void => {
  const { width, height } = extent(graph);
  if (width === 0 || height === 0 || !Number.isFinite(aspect)) {
    return;
  }
  const factor = Math.min(Math.max((aspect * height) / width, 1), MAX_STRETCH);
  graph.updateEachNodeAttributes((_id, attributes) => ({ ...attributes, x: attributes.x * factor }));
};

export const runLayout = (graph: NetworkGraph, onSettled: () => void): (() => void) => {
  let layout: FA2Layout | null = null;
  let limit: number | undefined;
  let next: number | undefined;
  let detach = (): void => undefined;

  const startPhase = (index: number): void => {
    const phase = PHASES[index];
    if (phase === undefined || graph.order === 0) {
      onSettled();
      return;
    }
    if (phase.avoidOverlap) {
      growToLayoutUnits(graph);
    }
    const current = new FA2Layout(graph, { settings: phase.settings, getEdgeWeight: "weight" });
    let iterations = 0;
    let finished = false;
    const finish = (): void => {
      if (finished) {
        return;
      }
      finished = true;
      window.clearTimeout(limit);
      detach();
      current.stop();
      next = window.setTimeout(() => {
        current.kill();
        startPhase(index + 1);
      }, 0);
    };
    const count = (): void => {
      iterations += 1;
      if (iterations >= phase.iterations) {
        finish();
      }
    };
    detach = () => {
      graph.removeListener("eachNodeAttributesUpdated", count);
    };
    layout = current;
    graph.on("eachNodeAttributesUpdated", count);
    limit = window.setTimeout(finish, PHASE_TIME_LIMIT_MS);
    current.start();
  };

  next = window.setTimeout(() => {
    startPhase(0);
  }, 0);

  return () => {
    window.clearTimeout(limit);
    window.clearTimeout(next);
    detach();
    layout?.kill();
  };
};
