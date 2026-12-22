import type { NodeDisplayData, EdgeDisplayData } from "sigma/types";
import { nodeSize } from "./buildGraph";
import type { NetworkGraph, SizeBy } from "./buildGraph";
import type { CanvasColors } from "./canvasColors";
import { colorKey, colorName } from "./palette";
import type { ColorBy } from "./palette";

export type View = {
  colors: CanvasColors;
  colorBy: ColorBy;
  sizeBy: SizeBy;
  ranked: readonly string[];
  highlight: string | null;
  selected: string | null;
  hovered: string | null;
  scale: number;
};

const SELECTED_GROWTH = 3;
export const MAX_FORCED_LABELS = 16;
const EDGE_SIZE = { link: 1.2, related: 1.2, parent: 1, topic: 0.6, project: 0.6 } as const;
const ACTIVE_EDGE_SIZE = 1.8;
const Z_FADED = 0;
const Z_NORMAL = 1;
const Z_ACTIVE = 2;

const activeNode = (graph: NetworkGraph, view: View): string | null => {
  const id = view.hovered ?? view.selected;
  return id !== null && graph.hasNode(id) ? id : null;
};

export const nodeAppearance = (
  graph: NetworkGraph,
  id: string,
  view: View,
): Partial<NodeDisplayData> => {
  const { node } = graph.getNodeAttributes(id);
  const active = activeNode(graph, view);
  const isSelected = id === view.selected;
  const isFocus = id === active || isSelected;
  const inNeighbourhood = active !== null && (isFocus || graph.areNeighbors(active, id));
  const faded =
    active !== null
      ? !inNeighbourhood
      : view.highlight !== null && colorKey(node, view.colorBy, view.ranked) !== view.highlight;
  const size = nodeSize(node, view.sizeBy) * view.scale + (isSelected ? SELECTED_GROWTH : 0);
  const base = { size, labelColor: view.colors.text, backdropColor: view.colors.surface };
  if (faded) {
    return { ...base, color: view.colors.faded, labelVisibility: "hidden", zIndex: Z_FADED };
  }
  const forced = inNeighbourhood && (isFocus || graph.neighbors(active).length <= MAX_FORCED_LABELS);
  return {
    ...base,
    color: view.colors.nodes[colorName(node, view.colorBy, view.ranked)],
    labelVisibility: forced ? "visible" : "auto",
    backdropVisibility: isFocus ? "visible" : "hidden",
    zIndex: inNeighbourhood ? Z_ACTIVE : Z_NORMAL,
  };
};

export const edgeAppearance = (
  graph: NetworkGraph,
  edge: string,
  view: View,
): Partial<EdgeDisplayData> => {
  const { kind } = graph.getEdgeAttributes(edge);
  const active = activeNode(graph, view);
  if (active !== null) {
    return graph.hasExtremity(edge, active)
      ? { color: view.colors.activeEdge, size: ACTIVE_EDGE_SIZE, zIndex: Z_ACTIVE }
      : { visibility: "hidden" };
  }
  if (view.highlight !== null) {
    return { color: view.colors.faded, size: EDGE_SIZE[kind], zIndex: Z_FADED };
  }
  return { color: view.colors.edges[kind], size: EDGE_SIZE[kind], zIndex: Z_NORMAL };
};
