import { useEffect, useRef, useState } from "react";
import { rememberView } from "./session";

export type SettingsPageName = "general" | "machines";

export type SessionPlace = { log: string; entry: number };

export type Route =
  | { section: "overview" }
  | { section: "inbox"; id: string | null; habit?: true }
  | { section: "knowledge"; page: "files"; path: string | null }
  | { section: "knowledge"; page: "network"; id: string | null }
  | { section: "knowledge"; page: "insights" }
  | { section: "knowledge"; page: "cost" }
  | { section: "activity"; view: "runs"; id: string | null }
  | { section: "activity"; view: "sessions"; id: string | null; place?: SessionPlace }
  | { section: "activity"; view: "repeated"; id: string | null }
  | { section: "activity"; view: "habits"; id: string | null }
  | { section: "settings"; page: SettingsPageName }
  | { section: "settings"; page: "flows"; flow: string | null }
  | { section: "settings"; page: "prompts"; name: string };

export type Section = Route["section"];

const ENTRY_NUMBER = /^\d+$/;

const decode = (parts: readonly string[]): string | null => {
  const raw = parts.join("/");
  if (raw === "") {
    return null;
  }
  try {
    return decodeURIComponent(raw);
  } catch {
    return null;
  }
};

const parseKnowledge = (parts: readonly string[]): Route => {
  const [first = "", ...rest] = parts;
  switch (first) {
    case "":
    case "files":
      return { section: "knowledge", page: "files", path: decode(rest) };
    case "network":
      return { section: "knowledge", page: "network", id: decode(rest) };
    case "insights":
      return { section: "knowledge", page: "insights" };
    case "cost":
      return { section: "knowledge", page: "cost" };
    default:
      return { section: "knowledge", page: "network", id: decode(parts) };
  }
};

const parseInbox = (parts: readonly string[]): Route => {
  const [first = "", ...rest] = parts;
  if (first !== "habits") {
    return { section: "inbox", id: decode(parts) };
  }
  const id = decode(rest);
  return id === null ? { section: "inbox", id } : { section: "inbox", id, habit: true };
};

const parseActivity = (parts: readonly string[]): Route => {
  const [first = "", ...rest] = parts;
  if (first === "repeated") {
    return { section: "activity", view: "repeated", id: decode(rest) };
  }
  if (first === "habits") {
    return { section: "activity", view: "habits", id: decode(rest) };
  }
  if (first !== "sessions") {
    return { section: "activity", view: "runs", id: decode(parts) };
  }
  const [session = "", log = "", entry = ""] = rest;
  const route = { section: "activity", view: "sessions", id: decode([session]) } as const;
  const logName = decode([log]);
  const valid =
    rest.length === 3 &&
    route.id !== null &&
    logName !== null &&
    ENTRY_NUMBER.test(entry) &&
    Number.isSafeInteger(Number(entry));
  return valid ? { ...route, place: { log: logName, entry: Number(entry) } } : route;
};

const parsePrompt = (parts: readonly string[]): Route => {
  const name = decode(parts);
  return name === null
    ? { section: "settings", page: "flows", flow: null }
    : { section: "settings", page: "prompts", name };
};

const parseSettings = (parts: readonly string[]): Route => {
  const [first = "", ...rest] = parts;
  switch (first) {
    case "machines":
      return { section: "settings", page: "machines" };
    case "flows":
      return { section: "settings", page: "flows", flow: decode(rest) };
    case "schedules":
      return { section: "settings", page: "flows", flow: null };
    case "prompts":
      return parsePrompt(rest);
    default:
      return { section: "settings", page: "general" };
  }
};

export const parseRoute = (hash: string): Route => {
  const [first = "", ...rest] = hash.replace(/^#\/?/, "").split("/");
  switch (first) {
    case "inbox":
      return parseInbox(rest);
    case "proposals":
      return { section: "inbox", id: null };
    case "knowledge":
      return parseKnowledge(rest);
    case "library":
      return { section: "knowledge", page: "files", path: decode(rest) };
    case "graph":
      return { section: "knowledge", page: "network", id: decode(rest) };
    case "footprint":
      return { section: "knowledge", page: "cost" };
    case "activity":
      return parseActivity(rest);
    case "runs":
      return { section: "activity", view: "runs", id: decode(rest) };
    case "changes":
      return { section: "activity", view: "runs", id: null };
    case "settings":
      return parseSettings(rest);
    case "prompts":
      return parsePrompt(rest);
    default:
      return { section: "overview" };
  }
};

const withPart = (base: string, part: string | null): string =>
  part === null ? base : `${base}/${encodeURIComponent(part)}`;

export const hrefFor = (route: Route): string => {
  switch (route.section) {
    case "overview":
      return "#/overview";
    case "inbox":
      return withPart(route.habit === true ? "#/inbox/habits" : "#/inbox", route.id);
    case "activity": {
      if (route.view === "runs") {
        return withPart("#/activity", route.id);
      }
      if (route.view === "repeated") {
        return withPart("#/activity/repeated", route.id);
      }
      if (route.view === "habits") {
        return withPart("#/activity/habits", route.id);
      }
      const session = withPart("#/activity/sessions", route.id);
      return route.id === null || route.place === undefined
        ? session
        : withPart(withPart(session, route.place.log), String(route.place.entry));
    }
    case "knowledge":
      if (route.page === "files") {
        return withPart("#/knowledge/files", route.path);
      }
      if (route.page === "network") {
        return withPart("#/knowledge/network", route.id);
      }
      return `#/knowledge/${route.page}`;
    case "settings":
      if (route.page === "flows") {
        return withPart("#/settings/flows", route.flow);
      }
      if (route.page === "prompts") {
        return withPart("#/settings/prompts", route.name);
      }
      return `#/settings/${route.page}`;
  }
};

export type Question = {
  keep: () => void;
  discard: () => void;
};

export type Blocker = {
  within: Section | null;
  ask: (question: Question) => void;
  withdraw: () => void;
};

const blockers = new Set<Blocker>();

export const blockRoute = (blocker: Blocker): (() => void) => {
  blockers.add(blocker);
  return () => {
    blockers.delete(blocker);
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  };
};

export const useRoute = (): Route => {
  const [hash, setHash] = useState(window.location.hash);
  const shown = useRef(hash);

  useEffect(() => {
    const show = (): void => {
      shown.current = window.location.hash;
      setHash(shown.current);
    };
    const onChange = (): void => {
      blockers.forEach((blocker) => {
        blocker.withdraw();
      });
      if (window.location.hash === shown.current) {
        return;
      }
      const { section } = parseRoute(window.location.hash);
      const blocker = [...blockers].find((candidate) => candidate.within !== section);
      if (blocker === undefined) {
        show();
        return;
      }
      blocker.ask({
        keep: () => {
          window.history.pushState(null, "", shown.current);
        },
        discard: show,
      });
    };
    window.addEventListener("hashchange", onChange);
    return () => {
      window.removeEventListener("hashchange", onChange);
    };
  }, []);

  useEffect(() => {
    rememberView(hash);
    const current = window.location.hash;
    const canonical = hrefFor(parseRoute(current));
    if (current !== "" && current !== canonical) {
      window.location.replace(canonical);
    }
  }, [hash]);

  return parseRoute(hash);
};
