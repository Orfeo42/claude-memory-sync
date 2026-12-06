import { SigmaContainer, useRegisterEvents, useSigma } from "@react-sigma/core";
import "@react-sigma/core/lib/style.css";
import Graphology from "graphology";
import forceAtlas2 from "graphology-layout-forceatlas2";
import { useEffect, useMemo } from "react";
import type { JSX } from "react";
import {
  BROKEN_COLOR,
  EDGE_COLORS,
  INFERRED_EDGE_COLOR,
  KIND_COLORS,
  ORPHAN_COLOR,
  PROMOTION_COLOR,
} from "./graphStyle";
import type { Graph, GraphNode } from "./types";

const LAYOUT_ITERATIONS = 200;

const nodeColor = (node: GraphNode): string => {
  if (node.broken_links > 0) {
    return BROKEN_COLOR;
  }
  if (node.orphan) {
    return ORPHAN_COLOR;
  }
  if (node.promotion_candidate) {
    return PROMOTION_COLOR;
  }
  return KIND_COLORS[node.kind];
};

const buildGraph = (data: Graph): Graphology => {
  const graph = new Graphology({ type: "directed", multi: true });
  const count = data.nodes.length;
  data.nodes.forEach((node, index) => {
    const angle = (2 * Math.PI * index) / Math.max(count, 1);
    graph.addNode(node.id, {
      label: node.name,
      x: Math.cos(angle),
      y: Math.sin(angle),
      size: 4 + 2 * Math.sqrt(node.in_degree),
      color: nodeColor(node),
    });
  });
  data.edges.forEach((edge) => {
    if (!graph.hasNode(edge.source) || !graph.hasNode(edge.target)) {
      return;
    }
    graph.addEdge(edge.source, edge.target, {
      size: 1,
      color:
        edge.provenance === "inferred"
          ? INFERRED_EDGE_COLOR
          : EDGE_COLORS[edge.kind],
    });
  });
  if (count > 1) {
    forceAtlas2.assign(graph, {
      iterations: LAYOUT_ITERATIONS,
      settings: forceAtlas2.inferSettings(graph),
    });
  }
  return graph;
};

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
    const graph = sigma.getGraph();
    graph.forEachNode((id) => {
      graph.setNodeAttribute(id, "highlighted", id === selectedId);
    });
    sigma.refresh();
  }, [sigma, selectedId]);

  return null;
};

type GraphCanvasProps = {
  data: Graph;
  selectedId: string | null;
  onSelect: (id: string) => void;
};

export const GraphCanvas = ({ data, selectedId, onSelect }: GraphCanvasProps): JSX.Element => {
  const graph = useMemo(() => buildGraph(data), [data]);

  return (
    <SigmaContainer className="graph-canvas" graph={graph}>
      <Interaction selectedId={selectedId} onSelect={onSelect} />
    </SigmaContainer>
  );
};
