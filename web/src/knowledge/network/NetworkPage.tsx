import {
  ActionIcon,
  Button,
  Group,
  Paper,
  SegmentedControl,
  Stack,
  Text,
} from "@mantine/core";
import {
  IconArrowsMaximize,
  IconArrowsMinimize,
  IconFocusCentered,
  IconMinus,
  IconPlus,
  IconShare2,
} from "@tabler/icons-react";
import { useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { getGraph, getNeighbourhood, searchGraph } from "../../api";
import { hrefFor } from "../../route";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import { PageHeader } from "../../ui/PageHeader";
import { useLoad } from "../../ui/useLoad";
import type { SizeBy } from "./buildGraph";
import { EMPTY_FILTER, isFiltered, toGraphFilter } from "./filters";
import type { Filter } from "./filters";
import { NetworkCanvas } from "./NetworkCanvas";
import type { CanvasHandle } from "./NetworkCanvas";
import { NetworkFilters } from "./NetworkFilters";
import { NetworkLegend } from "./NetworkLegend";
import { NetworkSearch } from "./NetworkSearch";
import { NodePanel } from "./NodePanel";
import { legendEntries, rankProjects } from "./palette";
import type { ColorBy } from "./palette";
import classes from "./Network.module.css";

const DEPTHS = ["1", "2", "3"] as const;
const ICON_SIZE = 18;

type Focus = {
  id: string;
  depth: number;
};

const select = (id: string | null): void => {
  window.location.hash = hrefFor({ section: "knowledge", page: "network", id });
};

type Props = {
  id: string | null;
};

export const NetworkPage = ({ id }: Props): JSX.Element => {
  const [filter, setFilter] = useState<Filter>(EMPTY_FILTER);
  const [focus, setFocus] = useState<Focus | null>(null);
  const [colorBy, setColorBy] = useState<ColorBy>("project");
  const [sizeBy, setSizeBy] = useState<SizeBy>("connections");
  const [highlight, setHighlight] = useState<string | null>(null);
  const [ranked, setRanked] = useState<readonly string[]>([]);
  const [fullscreen, setFullscreen] = useState(false);
  const bodyRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<CanvasHandle>(null);

  const graph = useLoad(
    async (signal) => {
      if (focus !== null) {
        return getNeighbourhood(focus.id, focus.depth, signal);
      }
      const data = await getGraph(toGraphFilter(filter), signal);
      if (!isFiltered(filter)) {
        setRanked(rankProjects(data.nodes));
      }
      return data;
    },
    [filter, focus],
  );
  const projects = useLoad(
    async (signal) => (await searchGraph({ limit: 1 }, signal)).projects,
    [],
  );

  useEffect(() => {
    const onKey = (event: KeyboardEvent): void => {
      const typing = event.target instanceof HTMLInputElement;
      if (event.key === "Escape" && !event.defaultPrevented && !typing && id !== null) {
        select(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
  }, [id]);

  useEffect(() => {
    const onChange = (): void => {
      setFullscreen(document.fullscreenElement !== null);
    };
    document.addEventListener("fullscreenchange", onChange);
    return () => {
      document.removeEventListener("fullscreenchange", onChange);
    };
  }, []);

  const toggleFullscreen = (): void => {
    if (document.fullscreenElement !== null) {
      void document.exitFullscreen();
      return;
    }
    void bodyRef.current?.requestFullscreen();
  };

  const data = graph.status === "ready" ? graph.data : null;
  const [seenId, setSeenId] = useState(id);
  if (id !== seenId) {
    setSeenId(id);
    const outside =
      graph.status !== "ready" || graph.reloading || !graph.data.nodes.some((node) => node.id === id);
    if (focus !== null && id !== null && id !== focus.id && outside) {
      setFocus({ ...focus, id });
    }
  }
  const entries = data === null ? [] : legendEntries(data.nodes, colorBy, ranked);
  const activeHighlight = entries.some((entry) => entry.key === highlight) ? highlight : null;
  const counts =
    data === null
      ? ""
      : `${String(data.nodes.length)} items and ${String(data.edges.length)} connections`;
  const focusName = data?.nodes.find((node) => node.id === focus?.id)?.name;

  return (
    <Stack gap="sm">
      <PageHeader
        title="Network"
        description={counts === "" ? "How your knowledge connects" : counts}
        actions={<NetworkSearch onPick={select} />}
      />
      <NetworkFilters
        filter={filter}
        projects={projects.status === "ready" ? projects.data : []}
        disabled={focus !== null}
        onChange={(next) => {
          setFilter(next);
          setHighlight(null);
        }}
      />
      {focus !== null && (
        <Paper withBorder p="xs">
          <Group justify="space-between" gap="sm">
            <Text>Showing only what is near {focusName ?? "the selected item"}</Text>
            <Group gap="sm">
              <Text size="sm">Steps</Text>
              <SegmentedControl
                aria-label="Steps"
                data={[...DEPTHS]}
                value={String(focus.depth)}
                onChange={(value) => {
                  setFocus({ ...focus, depth: Number(value) });
                }}
              />
              <Button
                variant="default"
                onClick={() => {
                  setFocus(null);
                }}
              >
                Show everything
              </Button>
            </Group>
          </Group>
        </Paper>
      )}
      {graph.status === "error" && <ErrorState message={graph.message} onRetry={graph.retry} />}
      {graph.status === "loading" && <Loading lines={8} />}
      {data !== null && (
        <div ref={bodyRef} className={classes.body}>
          <div className={classes.stage}>
            {data.nodes.length === 0 ? (
              <EmptyState
                icon={<IconShare2 aria-hidden />}
                title="Nothing to show"
                text={isFiltered(filter) ? "Nothing matches these filters." : "There is no knowledge yet."}
                action={
                  isFiltered(filter) ? (
                    <Button
                      onClick={() => {
                        setFilter(EMPTY_FILTER);
                      }}
                    >
                      Clear filters
                    </Button>
                  ) : undefined
                }
              />
            ) : (
              <>
                <NetworkLegend
                  entries={entries}
                  highlight={activeHighlight}
                  colorBy={colorBy}
                  sizeBy={sizeBy}
                  onHighlight={setHighlight}
                  onColorBy={(next) => {
                    setColorBy(next);
                    setHighlight(null);
                  }}
                  onSizeBy={setSizeBy}
                />
                <div className={classes.plot}>
                  <NetworkCanvas
                    ref={canvasRef}
                    data={data}
                    selectedId={id}
                    colorBy={colorBy}
                    sizeBy={sizeBy}
                    ranked={ranked}
                    highlight={activeHighlight}
                    focused={focus !== null}
                    label={`Network of ${counts}. Use the search box to open an item.`}
                    onSelect={select}
                  />
                  <Group gap={4} className={classes.controls}>
                    <ActionIcon
                      variant="default"
                      size="lg"
                      aria-label="Zoom in"
                      onClick={() => canvasRef.current?.zoomIn()}
                    >
                      <IconPlus size={ICON_SIZE} aria-hidden />
                    </ActionIcon>
                    <ActionIcon
                      variant="default"
                      size="lg"
                      aria-label="Zoom out"
                      onClick={() => canvasRef.current?.zoomOut()}
                    >
                      <IconMinus size={ICON_SIZE} aria-hidden />
                    </ActionIcon>
                    <ActionIcon
                      variant="default"
                      size="lg"
                      aria-label="Fit to screen"
                      onClick={() => canvasRef.current?.fit()}
                    >
                      <IconFocusCentered size={ICON_SIZE} aria-hidden />
                    </ActionIcon>
                    <ActionIcon
                      variant="default"
                      size="lg"
                      aria-label={fullscreen ? "Leave full screen" : "Full screen"}
                      onClick={toggleFullscreen}
                    >
                      {fullscreen ? (
                        <IconArrowsMinimize size={ICON_SIZE} aria-hidden />
                      ) : (
                        <IconArrowsMaximize size={ICON_SIZE} aria-hidden />
                      )}
                    </ActionIcon>
                  </Group>
                </div>
              </>
            )}
          </div>
          {id !== null && (
            <NodePanel
              id={id}
              focused={focus?.id === id}
              onFocus={() => {
                setFocus({ id, depth: 1 });
              }}
              onClose={() => {
                select(null);
              }}
            />
          )}
        </div>
      )}
    </Stack>
  );
};
