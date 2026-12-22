const CONTEXT = 3;

type Line = {
  mark: " " | "+" | "-";
  text: string;
};

const splitLines = (text: string): string[] =>
  text === "" ? [] : text.replace(/\n$/, "").split("\n");

const compare = (before: readonly string[], after: readonly string[]): Line[] => {
  const width = after.length + 1;
  const common = new Int32Array((before.length + 1) * width);
  const at = (row: number, column: number): number => common[row * width + column] ?? 0;
  for (let row = before.length - 1; row >= 0; row -= 1) {
    for (let column = after.length - 1; column >= 0; column -= 1) {
      common[row * width + column] =
        before[row] === after[column]
          ? at(row + 1, column + 1) + 1
          : Math.max(at(row + 1, column), at(row, column + 1));
    }
  }

  const lines: Line[] = [];
  let row = 0;
  let column = 0;
  while (row < before.length || column < after.length) {
    const removed = before[row];
    const added = after[column];
    if (removed !== undefined && removed === added) {
      lines.push({ mark: " ", text: removed });
      row += 1;
      column += 1;
    } else if (removed !== undefined && (added === undefined || at(row + 1, column) >= at(row, column + 1))) {
      lines.push({ mark: "-", text: removed });
      row += 1;
    } else {
      lines.push({ mark: "+", text: added ?? "" });
      column += 1;
    }
  }
  return lines;
};

export const lineDiff = (before: string, after: string): string => {
  const lines = compare(splitLines(before), splitLines(after));
  const near = lines.map((_, index) =>
    lines.slice(Math.max(0, index - CONTEXT), index + CONTEXT + 1).some((line) => line.mark !== " "),
  );
  const output: string[] = [];
  let oldLine = 1;
  let newLine = 1;
  lines.forEach((line, index) => {
    if (near[index] === true) {
      if (near[index - 1] !== true) {
        output.push(`@@ -${String(oldLine)} +${String(newLine)} @@`);
      }
      output.push(`${line.mark}${line.text}`);
    }
    oldLine += line.mark === "+" ? 0 : 1;
    newLine += line.mark === "-" ? 0 : 1;
  });
  return output.join("\n");
};
