const CONTEXT_LINES = 3;
const MAX_COMPARED_CELLS = 4_000_000;

type Operation = { sign: " " | "-" | "+"; text: string };

const compare = (before: readonly string[], after: readonly string[]): Operation[] => {
  const removeAll = (): Operation[] => [
    ...before.map((text): Operation => ({ sign: "-", text })),
    ...after.map((text): Operation => ({ sign: "+", text })),
  ];
  if (before.length * after.length > MAX_COMPARED_CELLS) {
    return removeAll();
  }
  const width = after.length + 1;
  const common = new Uint32Array((before.length + 1) * width);
  const at = (row: number, column: number): number => common[row * width + column] ?? 0;
  for (let row = before.length - 1; row >= 0; row -= 1) {
    for (let column = after.length - 1; column >= 0; column -= 1) {
      common[row * width + column] =
        before[row] === after[column]
          ? at(row + 1, column + 1) + 1
          : Math.max(at(row + 1, column), at(row, column + 1));
    }
  }
  const operations: Operation[] = [];
  let row = 0;
  let column = 0;
  while (row < before.length || column < after.length) {
    const removed = before[row];
    const added = after[column];
    if (removed !== undefined && removed === added) {
      operations.push({ sign: " ", text: removed });
      row += 1;
      column += 1;
    } else if (
      removed !== undefined &&
      (added === undefined || at(row + 1, column) >= at(row, column + 1))
    ) {
      operations.push({ sign: "-", text: removed });
      row += 1;
    } else if (added !== undefined) {
      operations.push({ sign: "+", text: added });
      column += 1;
    }
  }
  return operations;
};

export const lineDiff = (before: string, after: string): string => {
  const operations = compare(before.split("\n"), after.split("\n"));
  const shown = operations.map(() => false);
  operations.forEach(({ sign }, index) => {
    if (sign !== " ") {
      const end = Math.min(operations.length, index + CONTEXT_LINES + 1);
      for (let near = Math.max(0, index - CONTEXT_LINES); near < end; near += 1) {
        shown[near] = true;
      }
    }
  });
  const lines: string[] = [];
  let lineNumber = 1;
  operations.forEach(({ sign, text }, index) => {
    if (shown[index] === true) {
      if (shown[index - 1] !== true) {
        lines.push(`@@ line ${String(lineNumber)} @@`);
      }
      lines.push(`${sign}${text}`);
    }
    if (sign !== "-") {
      lineNumber += 1;
    }
  });
  return lines.join("\n");
};
