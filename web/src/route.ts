import { useEffect, useRef, useState } from "react";

export type SettingsPageName = "general" | "schedules" | "machines";

export type Route =
  | { section: "overview" }
  | { section: "inbox"; id: string | null }
  | { section: "knowledge"; page: "files"; path: string | null }
  | { section: "knowledge"; page: "network"; id: string | null }
  | { section: "knowledge"; page: "insights" }
  | { section: "knowledge"; page: "cost" }
  | { section: "activity"; id: string | null }
  | { section: "settings"; page: SettingsPageName }
  | { section: "settings"; page: "prompts"; name: string | null };

export type Section = Route["section"];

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

const parseSettings = (parts: readonly string[]): Route => {
  const [first = "", ...rest] = parts;
  switch (first) {
    case "schedules":
    case "machines":
      return { section: "settings", page: first };
    case "prompts":
      return { section: "settings", page: "prompts", name: decode(rest) };
    default:
      return { section: "settings", page: "general" };
  }
};

export const parseRoute = (hash: string): Route => {
  const [first = "", ...rest] = hash.replace(/^#\/?/, "").split("/");
  switch (first) {
    case "inbox":
      return { section: "inbox", id: decode(rest) };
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
    case "runs":
      return { section: "activity", id: decode(rest) };
    case "changes":
      return { section: "activity", id: null };
    case "settings":
      return parseSettings(rest);
    case "prompts":
      return { section: "settings", page: "prompts", name: decode(rest) };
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
      return withPart("#/inbox", route.id);
    case "activity":
      return withPart("#/activity", route.id);
    case "knowledge":
      if (route.page === "files") {
        return withPart("#/knowledge/files", route.path);
      }
      if (route.page === "network") {
        return withPart("#/knowledge/network", route.id);
      }
      return `#/knowledge/${route.page}`;
    case "settings":
      return route.page === "prompts"
        ? withPart("#/settings/prompts", route.name)
        : `#/settings/${route.page}`;
  }
};

type Blocker = (leave: () => void) => void;

const blockers = new Set<Blocker>();
let passing = false;

export const blockRoute = (blocker: Blocker): (() => void) => {
  blockers.add(blocker);
  return () => {
    blockers.delete(blocker);
  };
};

export const replaceRoute = (hash: string): void => {
  window.history.replaceState(window.history.state, "", hash);
  window.dispatchEvent(new HashChangeEvent("hashchange"));
};

const entryIndex = (): number | null => {
  const state: unknown = window.history.state;
  return typeof state === "object" &&
    state !== null &&
    "routeIndex" in state &&
    typeof state.routeIndex === "number"
    ? state.routeIndex
    : null;
};

export const useRoute = (): Route => {
  const [hash, setHash] = useState(window.location.hash);
  const position = useRef(0);

  useEffect(() => {
    position.current = entryIndex() ?? 0;
    window.history.replaceState({ routeIndex: position.current }, "");
    const onChange = (): void => {
      const index = entryIndex() ?? position.current + 1;
      window.history.replaceState({ routeIndex: index }, "");
      const offset = index - position.current;
      const [ask] = blockers;
      if (offset !== 0 && ask !== undefined && !passing) {
        window.history.go(-offset);
        ask(() => {
          passing = true;
          window.history.go(offset);
        });
        return;
      }
      if (offset !== 0) {
        passing = false;
      }
      position.current = index;
      setHash(window.location.hash);
    };
    window.addEventListener("hashchange", onChange);
    return () => {
      window.removeEventListener("hashchange", onChange);
    };
  }, []);

  useEffect(() => {
    const current = window.location.hash;
    const canonical = hrefFor(parseRoute(current));
    if (current !== "" && current !== canonical) {
      replaceRoute(canonical);
    }
  }, [hash]);

  return parseRoute(hash);
};
