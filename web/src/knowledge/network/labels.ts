import type { EdgeKind, NodeKind } from "../../types";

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
