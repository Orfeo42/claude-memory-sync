type Point = {
  x: number;
  y: number;
};

export type Target = Point & {
  ratio: number;
};

const MARGIN = 1.5;
const MIN_RATIO = 0.12;
const MAX_RATIO = 0.7;

export const frameAround = (centre: Point, others: readonly Point[]): Target => {
  const reachX = Math.max(0, ...others.map((point) => Math.abs(point.x - centre.x)));
  const reachY = Math.max(0, ...others.map((point) => Math.abs(point.y - centre.y)));
  const ratio = 2 * Math.max(reachX, reachY) * MARGIN;
  return { x: centre.x, y: centre.y, ratio: Math.min(Math.max(ratio, MIN_RATIO), MAX_RATIO) };
};
