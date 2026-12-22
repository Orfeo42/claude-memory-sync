import { Center, Group, Loader, Text, useComputedColorScheme } from "@mantine/core";
import { useReducedMotion } from "@mantine/hooks";
import { useEffect, useImperativeHandle, useRef, useState } from "react";
import type { JSX, Ref } from "react";
import Sigma, { DEFAULT_STYLES } from "sigma";
import { layerFill, sdfCircle, sdfDiamond } from "sigma/rendering";
import { frameAround } from "./camera";
import { edgeAppearance, nodeAppearance } from "./appearance";
import type { View } from "./appearance";
import { addIsolated, buildNetwork } from "./buildGraph";
import type { NetworkEdge, NetworkNode, SizeBy } from "./buildGraph";
import { readCanvasColors } from "./canvasColors";
import { runLayout, stretchToAspect } from "./layout";
import type { ColorBy } from "./palette";
import type { Graph } from "../../types";
import classes from "./Network.module.css";

const LABEL_SIZE = 14;
const CAMERA_MS = 400;
const REFERENCE_WIDTH = 900;
const MIN_SIZE_SCALE = 0.6;
const SHADOW_BLUR = 4;
const SMALL_GRAPH_ORDER = 40;
const SMALL_GRAPH_PADDING = 130;
const PADDING = 24;
const ZOOM_FACTOR = 1.5;

export type CanvasHandle = {
  zoomIn: () => void;
  zoomOut: () => void;
  fit: () => void;
};

type Renderer = Sigma<NetworkNode, NetworkEdge>;

type Props = {
  data: Graph;
  selectedId: string | null;
  colorBy: ColorBy;
  sizeBy: SizeBy;
  ranked: readonly string[];
  highlight: string | null;
  label: string;
  focused: boolean;
  onSelect: (id: string | null) => void;
  ref: Ref<CanvasHandle>;
};

export const NetworkCanvas = ({
  data,
  selectedId,
  colorBy,
  sizeBy,
  ranked,
  highlight,
  label,
  focused,
  onSelect,
  ref,
}: Props): JSX.Element => {
  const scheme = useComputedColorScheme("light", { getInitialValueInEffect: false });
  const reducedMotion = useReducedMotion(undefined, { getInitialValueInEffect: false });
  const containerRef = useRef<HTMLDivElement>(null);
  const rendererRef = useRef<Renderer | null>(null);
  const viewRef = useRef<View>({
    colors: readCanvasColors(scheme),
    colorBy,
    sizeBy,
    ranked,
    highlight,
    selected: selectedId,
    hovered: null,
    scale: 1,
  });
  const selectRef = useRef(onSelect);
  const [settled, setSettled] = useState<Graph | null>(null);

  useEffect(() => {
    selectRef.current = onSelect;
  }, [onSelect]);

  useEffect(() => {
    viewRef.current = {
      ...viewRef.current,
      colors: readCanvasColors(scheme),
      colorBy,
      sizeBy,
      ranked,
      highlight,
      selected: selectedId,
    };
    rendererRef.current?.refresh();
  }, [scheme, colorBy, sizeBy, ranked, highlight, selectedId]);

  useEffect(() => {
    const { graph, isolated } = buildNetwork(data);
    viewRef.current = { ...viewRef.current, hovered: null };
    let renderer: Renderer | null = null;
    const stop = runLayout(graph, () => {
      const container = containerRef.current;
      if (container === null) {
        return;
      }
      stretchToAspect(graph, container.clientWidth / container.clientHeight);
      const scale = Math.sqrt(container.clientWidth / REFERENCE_WIDTH);
      viewRef.current = { ...viewRef.current, scale: Math.min(Math.max(scale, MIN_SIZE_SCALE), 1) };
      addIsolated(graph, isolated);
      const created: Renderer = new Sigma<NetworkNode, NetworkEdge>(graph, container, {
        primitives: { nodes: { shapes: [sdfCircle(), sdfDiamond()], layers: [layerFill()] } },
        styles: {
          nodes: {
            ...DEFAULT_STYLES.nodes,
            size: { attribute: "size" },
            shape: { attribute: "shape" },
            labelSize: LABEL_SIZE,
            backdropShadowBlur: SHADOW_BLUR,
          },
          edges: DEFAULT_STYLES.edges,
        },
        settings: {
          itemSizesReference: "screen",
          autoRescale: true,
          stagePadding: data.nodes.length <= SMALL_GRAPH_ORDER ? SMALL_GRAPH_PADDING : PADDING,
          minEdgeThickness: 0.5,
          labelDensity: 1,
          labelGridCellSize: 150,
          labelRenderedSizeThreshold: 9,
          allowInvalidContainer: true,
        },
        nodeReducer: (id) => nodeAppearance(graph, id, viewRef.current),
        edgeReducer: (id) => edgeAppearance(graph, id, viewRef.current),
      });
      const hover = (id: string | null): void => {
        viewRef.current = { ...viewRef.current, hovered: id };
        created.refresh();
      };
      created.on("enterNode", ({ node }) => {
        hover(node);
      });
      created.on("leaveNode", () => {
        hover(null);
      });
      created.on("clickNode", ({ node }) => {
        selectRef.current(node);
      });
      created.on("clickStage", () => {
        selectRef.current(null);
      });
      renderer = created;
      rendererRef.current = created;
      setSettled(data);
    });
    return () => {
      stop();
      renderer?.kill();
      rendererRef.current = null;
    };
  }, [data]);

  const isSettled = settled === data;

  useEffect(() => {
    const renderer = rendererRef.current;
    if (renderer === null || selectedId === null || !isSettled) {
      return;
    }
    const position = renderer.getNodeDisplayData(selectedId);
    if (position === undefined || focused) {
      return;
    }
    const around = renderer
      .getGraph()
      .neighbors(selectedId)
      .flatMap((neighbour) => renderer.getNodeDisplayData(neighbour) ?? []);
    const target = frameAround(position, around);
    void renderer.getCamera().animate(target, { duration: reducedMotion ? 0 : CAMERA_MS });
  }, [selectedId, isSettled, reducedMotion, focused]);

  useImperativeHandle(
    ref,
    () => ({
      zoomIn: () => {
        void rendererRef.current?.getCamera().zoomIn({ factor: ZOOM_FACTOR });
      },
      zoomOut: () => {
        void rendererRef.current?.getCamera().zoomOut({ factor: ZOOM_FACTOR });
      },
      fit: () => {
        void rendererRef.current?.getCamera().reset();
      },
    }),
    [],
  );

  return (
    <>
      <div
        ref={containerRef}
        className={classes.canvas}
        role="img"
        aria-label={label}
        aria-busy={!isSettled}
      />
      {!isSettled && (
        <Center className={classes.arranging} role="status">
          <Group gap="sm">
            <Loader size="sm" />
            <Text>Arranging the network…</Text>
          </Group>
        </Center>
      )}
    </>
  );
};
