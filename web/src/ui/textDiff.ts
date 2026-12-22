import { OMIT_HEADERS, createTwoFilesPatch } from "diff";

const CONTEXT_LINES = 3;
const MAX_EDIT_LENGTH = 2000;
const TIMEOUT_MS = 1000;

const terminated = (text: string): string =>
  text === "" || text.endsWith("\n") ? text : `${text}\n`;

const linesOf = (text: string): string[] =>
  text === "" ? [] : text.replace(/\n$/, "").split("\n");

export const textDiff = (before: string, after: string): string => {
  const onlyFinalNewline = terminated(before) === terminated(after);
  const patch = createTwoFilesPatch(
    "",
    "",
    onlyFinalNewline ? before : terminated(before),
    onlyFinalNewline ? after : terminated(after),
    undefined,
    undefined,
    {
      context: CONTEXT_LINES,
      headerOptions: OMIT_HEADERS,
      maxEditLength: MAX_EDIT_LENGTH,
      timeout: TIMEOUT_MS,
    },
  );
  if (patch !== undefined) {
    return patch.replace(/\n$/, "");
  }
  const removed = linesOf(before);
  const added = linesOf(after);
  return [
    `@@ -1,${String(removed.length)} +1,${String(added.length)} @@`,
    ...removed.map((line) => `-${line}`),
    ...added.map((line) => `+${line}`),
  ].join("\n");
};
