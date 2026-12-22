import type { EdgeKind } from "../../types";
import { COLOR_NAMES } from "./palette";
import type { ColorName } from "./palette";

export type Scheme = "light" | "dark";

export type CanvasColors = {
  nodes: Record<ColorName, string>;
  edges: Record<EdgeKind, string>;
  activeEdge: string;
  faded: string;
  text: string;
  surface: string;
};

type Tokens = {
  nodeShade: string;
  edges: Record<EdgeKind, string>;
  activeEdge: string;
  faded: string;
  text: string;
  surface: string;
};

const TOKENS: Record<Scheme, Tokens> = {
  light: {
    nodeShade: "6",
    edges: { link: "gray-5", related: "gray-5", parent: "orange-3", topic: "gray-3", project: "gray-3" },
    activeEdge: "gray-8",
    faded: "gray-2",
    text: "gray-9",
    surface: "white",
  },
  dark: {
    nodeShade: "4",
    edges: { link: "dark-2", related: "dark-2", parent: "dark-3", topic: "dark-4", project: "dark-4" },
    activeEdge: "dark-0",
    faded: "dark-5",
    text: "dark-0",
    surface: "dark-7",
  },
};

export const readCanvasColors = (scheme: Scheme): CanvasColors => {
  const styles = getComputedStyle(document.documentElement);
  const read = (token: string): string => styles.getPropertyValue(`--mantine-color-${token}`).trim();
  const tokens = TOKENS[scheme];
  const nodes: Record<ColorName, string> = {
    indigo: "",
    teal: "",
    grape: "",
    green: "",
    pink: "",
    cyan: "",
    lime: "",
    red: "",
    orange: "",
    gray: "",
  };
  COLOR_NAMES.forEach((name) => {
    nodes[name] = read(`${name}-${tokens.nodeShade}`);
  });
  return {
    nodes,
    edges: {
      link: read(tokens.edges.link),
      related: read(tokens.edges.related),
      parent: read(tokens.edges.parent),
      topic: read(tokens.edges.topic),
      project: read(tokens.edges.project),
    },
    activeEdge: read(tokens.activeEdge),
    faded: read(tokens.faded),
    text: read(tokens.text),
    surface: read(tokens.surface),
  };
};
