import type { EdgeKind, NodeKind } from "../../types";

const HOME_PREFIX = "HOME-";

export const KIND_LABELS: Record<NodeKind, string> = {
  memory: "Note",
  rule: "Rule",
  skill: "Skill",
  agent: "Agent",
  instructions: "Instructions",
  topic: "Topic",
  project: "Project",
};

export const EDGE_LABELS: Record<EdgeKind, string> = {
  link: "Link",
  related: "Related",
  parent: "Sub-topic",
  topic: "Topic",
  project: "Project",
};

export const projectLabel = (project: string): string => {
  if (project === "") {
    return "Global";
  }
  if (project === "HOME") {
    return "Home";
  }
  return project.startsWith(HOME_PREFIX) ? project.slice(HOME_PREFIX.length) : project;
};
