export type LabelBox = {
  id: string;
  left: number;
  middle: number;
  width: number;
  height: number;
};

const overlaps = (first: LabelBox, second: LabelBox): boolean =>
  first.left < second.left + second.width &&
  second.left < first.left + first.width &&
  Math.abs(first.middle - second.middle) < (first.height + second.height) / 2;

export const crowdedLabels = (boxes: readonly LabelBox[]): ReadonlySet<string> => {
  const kept: LabelBox[] = [];
  const crowded = new Set<string>();
  for (const box of boxes) {
    if (kept.some((other) => overlaps(box, other))) {
      crowded.add(box.id);
    } else {
      kept.push(box);
    }
  }
  return crowded;
};
