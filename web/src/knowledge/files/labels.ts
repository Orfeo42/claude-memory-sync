import type { LibraryKind, NodeKind, SearchSort } from "../../types";

const MS_PER_SECOND = 1000;

export const KIND_LABELS: Record<NodeKind | LibraryKind, string> = {
  memory: "Note",
  rule: "Rule",
  skill: "Skill",
  "skill-file": "Skill file",
  agent: "Agent",
  instructions: "Instructions",
  topic: "Topic",
  project: "Project",
  other: "File",
};

export const FILTER_KINDS: readonly NodeKind[] = [
  "rule",
  "skill",
  "agent",
  "instructions",
  "memory",
  "topic",
];

export const SORT_OPTIONS: readonly { value: SearchSort; label: string }[] = [
  { value: "updated", label: "Last change" },
  { value: "name", label: "Name" },
  { value: "size", label: "Size" },
  { value: "uses", label: "Uses" },
  { value: "connections", label: "Links" },
];

export const isoFromUnix = (seconds: number): string | null =>
  seconds <= 0 ? null : new Date(seconds * MS_PER_SECOND).toISOString();

export const counted = (count: number, word: string): string =>
  `${String(count)} ${word}${count === 1 ? "" : "s"}`;

export const fileName = (path: string): string =>
  path.slice(path.lastIndexOf("/") + 1);
