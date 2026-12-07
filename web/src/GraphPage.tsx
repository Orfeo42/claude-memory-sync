import { useCallback, useEffect, useState } from "react";
import type { ChangeEvent, JSX } from "react";
import { errorMessage, getGraph } from "./api";
import type { GraphFilter } from "./api";
import { GraphCanvas } from "./GraphCanvas";
import { GraphLegend } from "./GraphLegend";
import { GraphNodePanel } from "./GraphNodePanel";
import { GraphReport } from "./GraphReport";
import { SIZE_BY, isSizeBy, nodeHref } from "./graphStyle";
import type { SizeBy } from "./graphStyle";
import { NODE_KINDS, isNodeKind } from "./types";
import type { Graph } from "./types";

const NODE_TYPES = ["user", "feedback", "project", "reference"] as const;

const EMPTY_FILTER: GraphFilter = {
  project: "",
  kind: "",
  type: "",
  orphans: false,
  broken: false,
  index: false,
  projects: true,
};

type View = "graph" | "report";

type GraphPageProps = {
  selectedId: string | null;
};

export const GraphPage = ({ selectedId }: GraphPageProps): JSX.Element => {
  const [filter, setFilter] = useState<GraphFilter>(EMPTY_FILTER);
  const [view, setView] = useState<View>("graph");
  const [sizeBy, setSizeBy] = useState<SizeBy>("links");
  const [graph, setGraph] = useState<Graph | null>(null);
  const [projects, setProjects] = useState<string[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        const data = await getGraph(filter, controller.signal);
        setError(null);
        setGraph(data);
        setProjects((known) => {
          if (known !== null) {
            return known;
          }
          const names = data.nodes.map((node) => node.project);
          return [...new Set(names)].filter((name) => name !== "").sort();
        });
      } catch (loadError: unknown) {
        if (!controller.signal.aborted) {
          setError(errorMessage(loadError));
        }
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, [filter]);

  const select = useCallback((id: string): void => {
    setView("graph");
    window.location.hash = nodeHref(id);
  }, []);

  const onKind = (event: ChangeEvent<HTMLSelectElement>): void => {
    const kind = event.target.value;
    setFilter({ ...filter, kind: isNodeKind(kind) ? kind : "" });
  };

  return (
    <div className="stack">
      <h2>Graph</h2>
      <div className="graph-filters">
        <label>
          Project
          <input
            type="text"
            list="graph-projects"
            value={filter.project}
            onChange={(event) => {
              setFilter({ ...filter, project: event.target.value });
            }}
          />
        </label>
        <datalist id="graph-projects">
          {(projects ?? []).map((name) => (
            <option key={name} value={name} />
          ))}
        </datalist>
        <label>
          Kind
          <select value={filter.kind} onChange={onKind}>
            <option value="">any</option>
            {NODE_KINDS.map((kind) => (
              <option key={kind} value={kind}>
                {kind}
              </option>
            ))}
          </select>
        </label>
        <label>
          Type
          <select
            value={filter.type}
            onChange={(event) => {
              setFilter({ ...filter, type: event.target.value });
            }}
          >
            <option value="">any</option>
            {NODE_TYPES.map((type) => (
              <option key={type} value={type}>
                {type}
              </option>
            ))}
          </select>
        </label>
        <label>
          <input
            type="checkbox"
            checked={filter.orphans}
            onChange={(event) => {
              setFilter({ ...filter, orphans: event.target.checked });
            }}
          />
          orphans only
        </label>
        <label>
          <input
            type="checkbox"
            checked={filter.broken}
            onChange={(event) => {
              setFilter({ ...filter, broken: event.target.checked });
            }}
          />
          broken links only
        </label>
        <label>
          <input
            type="checkbox"
            checked={filter.projects}
            onChange={(event) => {
              setFilter({ ...filter, projects: event.target.checked });
            }}
          />
          Projects
        </label>
        <label>
          <input
            type="checkbox"
            checked={filter.index}
            onChange={(event) => {
              setFilter({ ...filter, index: event.target.checked });
            }}
          />
          Index files
        </label>
        <label>
          Size by
          <select
            value={sizeBy}
            onChange={(event) => {
              const next = event.target.value;
              setSizeBy(isSizeBy(next) ? next : "links");
            }}
          >
            {SIZE_BY.map((option) => (
              <option key={option} value={option}>
                {option}
              </option>
            ))}
          </select>
        </label>
        <div className="view-toggle" role="group" aria-label="View">
          <button
            type="button"
            aria-pressed={view === "graph"}
            onClick={() => {
              setView("graph");
            }}
          >
            Graph
          </button>
          <button
            type="button"
            aria-pressed={view === "report"}
            onClick={() => {
              setView("report");
            }}
          >
            Report
          </button>
        </div>
      </div>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      <div className="split">
        <div className="detail-pane">
          {view === "report" ? (
            <GraphReport onSelect={select} />
          ) : graph === null ? (
            error === null && <p className="hint">Loading…</p>
          ) : (
            <>
              <small>
                {graph.nodes.length} nodes, {graph.edges.length} edges
              </small>
              <GraphCanvas data={graph} sizeBy={sizeBy} selectedId={selectedId} onSelect={select} />
              <GraphLegend />
            </>
          )}
        </div>
        {selectedId !== null && (
          <aside className="graph-panel" aria-label="Node">
            <GraphNodePanel id={selectedId} />
          </aside>
        )}
      </div>
    </div>
  );
};
