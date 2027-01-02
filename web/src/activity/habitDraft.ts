import type { HabitText } from "../types";

export type HabitDraft = {
  name: string;
  definition: string;
  instead: string;
  signs: string;
  notThis: string;
};

export const toDraft = (text: HabitText): HabitDraft => ({
  name: text.name,
  definition: text.definition,
  instead: text.instead,
  signs: text.signs.join("\n"),
  notThis: text.not_this.join("\n"),
});

const toLines = (text: string): string[] =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");

export const toText = (draft: HabitDraft): HabitText => ({
  name: draft.name,
  definition: draft.definition,
  instead: draft.instead,
  signs: toLines(draft.signs),
  not_this: toLines(draft.notThis),
});

export const restoreDraft = (stored: unknown, instead: string): HabitDraft | null =>
  typeof stored === "object" &&
  stored !== null &&
  "name" in stored &&
  typeof stored.name === "string" &&
  "definition" in stored &&
  typeof stored.definition === "string" &&
  "signs" in stored &&
  typeof stored.signs === "string" &&
  "notThis" in stored &&
  typeof stored.notThis === "string"
    ? {
        name: stored.name,
        definition: stored.definition,
        instead: "instead" in stored && typeof stored.instead === "string" ? stored.instead : instead,
        signs: stored.signs,
        notThis: stored.notThis,
      }
    : null;
