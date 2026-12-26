import type { ChatMessage } from "./types";

const PREFIX = "session:";
const RELOADED_KEY = `${PREFIX}reloaded`;
const RELOAD_GAP_MS = 10_000;
const PROBE_PATH = "/oauth2/auth";
const UNAUTHORIZED = 401;

export type SessionCheck = "alive" | "blocked";

type Draft = {
  name: string;
  value: unknown;
};

const drafts = new Set<Draft>();
let check: Promise<SessionCheck> | null = null;
let leavingSaved = false;
let reloadedAt = 0;

const here = (): string => `${window.location.pathname}${window.location.search}`;

const draftKey = (name: string): string => `${PREFIX}draft:${here()} ${name}`;

const viewKey = (): string => `${PREFIX}view:${here()}`;

const readItem = (key: string): string | null => {
  try {
    return window.sessionStorage.getItem(key);
  } catch {
    return null;
  }
};

const takeItem = (key: string): string | null => {
  try {
    const value = window.sessionStorage.getItem(key);
    window.sessionStorage.removeItem(key);
    return value;
  } catch {
    return null;
  }
};

const writeItem = (key: string, value: string): boolean => {
  try {
    window.sessionStorage.setItem(key, value);
    return true;
  } catch {
    return false;
  }
};

export const registerDraft = (name: string, value: unknown): (() => void) => {
  const draft = { name, value };
  drafts.add(draft);
  return () => {
    drafts.delete(draft);
  };
};

export const hasDraft = (name: string): boolean => readItem(draftKey(name)) !== null;

export const takeDraft = (name: string): unknown => {
  const stored = takeItem(draftKey(name));
  if (stored === null) {
    return undefined;
  }
  try {
    const value: unknown = JSON.parse(stored);
    return value;
  } catch {
    return undefined;
  }
};

export const restoreView = (): void => {
  const hash = takeItem(viewKey());
  if (hash !== null && window.location.hash === "") {
    window.history.replaceState(null, "", hash);
  }
};

export const rememberView = (): void => {
  if (window.location.hash === "") {
    takeItem(viewKey());
    return;
  }
  writeItem(viewKey(), window.location.hash);
};

export const trackView = (): void => {
  rememberView();
  window.addEventListener("hashchange", rememberView);
};

export const isLeavingSaved = (): boolean => leavingSaved;

export const returnUnanswered = (
  messages: readonly ChatMessage[],
  draft: string,
): { messages: readonly ChatMessage[]; draft: string } => {
  const last = messages.at(-1);
  if (last?.role !== "user") {
    return { messages, draft };
  }
  return { messages: messages.slice(0, -1), draft: [last.content, draft].filter(Boolean).join("\n") };
};

const leave = async (): Promise<SessionCheck> => {
  if (document.visibilityState === "hidden") {
    await new Promise<void>((resolve) => {
      const shown = (): void => {
        if (document.visibilityState !== "hidden") {
          document.removeEventListener("visibilitychange", shown);
          resolve();
        }
      };
      document.addEventListener("visibilitychange", shown);
    });
  }
  let status: number;
  try {
    ({ status } = await fetch(PROBE_PATH, { cache: "no-store" }));
  } catch {
    return "alive";
  }
  if (status !== UNAUTHORIZED) {
    return "alive";
  }
  if (Date.now() - Math.max(reloadedAt, Number(readItem(RELOADED_KEY) ?? 0)) < RELOAD_GAP_MS) {
    return "blocked";
  }
  const unsaved = [...drafts].filter((draft) => draft.value !== undefined);
  const written = unsaved.map((draft) => writeItem(draftKey(draft.name), JSON.stringify(draft.value)));
  leavingSaved = !written.includes(false);
  reloadedAt = Date.now();
  writeItem(RELOADED_KEY, String(reloadedAt));
  window.location.reload();
  if (!leavingSaved) {
    return "blocked";
  }
  return new Promise<never>(() => undefined);
};

export const checkSession = (): Promise<SessionCheck> => {
  check ??= leave().finally(() => {
    check = null;
  });
  return check;
};
