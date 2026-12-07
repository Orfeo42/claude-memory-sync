import { SigmaContainer, useRegisterEvents, useSigma } from "@react-sigma/core";
import "@react-sigma/core/lib/style.css";
import type Graphology from "graphology";
import { DEFAULT_STYLES } from "sigma";
import type { SigmaOptions } from "sigma/types";
import { useEffect, useMemo } from "react";
import type { JSX } from "react";
import { SELECTED_ATTRIBUTE, buildGraph, reduceEdge, reduceNode } from "./graphBuild";
import type { SizeBy } from "./graphStyle";
import type { Graph } from "./types";

type InteractionProps = {
  selectedId: string | null;
  onSelect: (id: string) => void;
};

const Interaction = ({ selectedId, onSelect }: InteractionProps): JSX.Element | null => {
  const sigma = useSigma();
  const registerEvents = useRegisterEvents();

  useEffect(() => {
    registerEvents({
      clickNode: (event) => {
        onSelect(event.node);
      },
    });
  }, [registerEvents, onSelect]);

  useEffect(() => {
    sigma.getGraph().setAttribute(SELECTED_ATTRIBUTE, selectedId);
    sigma.getGraph().forEachNode((id) => {
      sigma.setNodeState(id, { isHighlighted: id === selectedId });
    });
    sigma.refresh();
  }, [sigma, selectedId]);

  return null;
};

type GraphCanvasProps = {
  data: Graph;
  sizeBy: SizeBy;
  selectedId: string | null;
  onSelect: (id: string) => void;
};

const themeColor = (name: string): string =>
  getComputedStyle(document.documentElement).getPropertyValue(name).trim();

const sigmaOptions = (graph: Graphology): Partial<SigmaOptions> => ({
  nodeReducer: (id, _data, attrs) => reduceNode(graph, id, attrs.forceLabel === true),
  edgeReducer: (id) => reduceEdge(graph, id),
  styles: {
    nodes: {
      ...DEFAULT_STYLES.nodes,
      labelColor: themeColor("--text"),
      backdropColor: themeColor("--surface"),
      labelVisibility: {
        whenState: ["isHighlighted", "isHovered"],
        then: "visible",
        else: "auto",
      },
    },
    edges: DEFAULT_STYLES.edges,
  },
});

export const GraphCanvas = ({ data, sizeBy, selectedId, onSelect }: GraphCanvasProps): JSX.Element => {
  const graph = useMemo(() => buildGraph(data, sizeBy), [data, sizeBy]);
  const options = useMemo(() => sigmaOptions(graph), [graph]);

  return (
    <SigmaContainer className="graph-canvas" graph={graph} options={options}>
      <Interaction selectedId={selectedId} onSelect={onSelect} />
    </SigmaContainer>
  );
};
