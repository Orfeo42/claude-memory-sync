import { useEffect, useState } from "react";
import type { JSX } from "react";
import Markdown from "react-markdown";
import { ApiError, errorMessage, getGraphNode } from "./api";
import { formatBytes, formatUnixTime } from "./format";
import { nodeHref, topicId } from "./graphStyle";
import type { Neighbour, NodeDetail } from "./types";

type NeighbourListProps = {
  title: string;
  items: readonly Neighbour[];
};

const NeighbourList = ({ title, items }: NeighbourListProps): JSX.Element => (
  <section aria-label={title}>
    <h3>{title}</h3>
    {items.length === 0 ? (
      <p className="hint">None.</p>
    ) : (
      <ul className="plain-list">
        {items.map((item) => (
          <li key={`${item.id}|${item.edge_kind}`}>
            <a href={nodeHref(item.id)}>{item.name}</a>{" "}
            <small>
              {item.project === "" ? "global" : item.project} · {item.kind} ·{" "}
              {item.edge_kind}
              {item.provenance === "inferred" ? " · inferred" : ""}
            </small>
          </li>
        ))}
      </ul>
    )}
  </section>
);

type GraphNodePanelProps = {
  id: string;
};

type Loaded =
  | { id: string; state: "ready"; detail: NodeDetail }
  | { id: string; state: "missing" }
  | { id: string; state: "error"; message: string };

type TopicLinksProps = {
  slugs: readonly string[];
};

const TopicLinks = ({ slugs }: TopicLinksProps): JSX.Element =>
  slugs.length === 0 ? (
    <>—</>
  ) : (
    <>
      {slugs.map((slug, index) => (
        <span key={slug}>
          {index > 0 && ", "}
          <a href={nodeHref(topicId(slug))}>{slug}</a>
        </span>
      ))}
    </>
  );

export const GraphNodePanel = ({ id }: GraphNodePanelProps): JSX.Element => {
  const [loaded, setLoaded] = useState<Loaded | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        const detail = await getGraphNode(id, controller.signal);
        setLoaded({ id, state: "ready", detail });
      } catch (loadError: unknown) {
        if (controller.signal.aborted) {
          return;
        }
        if (loadError instanceof ApiError && loadError.status === 404) {
          setLoaded({ id, state: "missing" });
          return;
        }
        setLoaded({ id, state: "error", message: errorMessage(loadError) });
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, [id]);

  if (loaded === null || loaded.id !== id) {
    return <p className="hint">Loading…</p>;
  }
  if (loaded.state === "missing") {
    return <p className="hint">Node not found.</p>;
  }
  if (loaded.state === "error") {
    return (
      <p className="error-text" role="alert">
        {loaded.message}
      </p>
    );
  }

  const { node, content, links_out, links_in, broken } = loaded.detail;

  if (node.kind === "topic" || node.kind === "project") {
    return (
      <div className="stack">
        <h2>{node.name}</h2>
        <code>{node.id}</code>
        <dl className="facts">
          <div className="fact">
            <dt>Kind</dt>
            <dd>{node.kind}</dd>
          </div>
          {node.kind === "topic" && (
            <>
              <div className="fact">
                <dt>Description</dt>
                <dd>{node.description === "" ? "—" : node.description}</dd>
              </div>
              <div className="fact">
                <dt>Level</dt>
                <dd>{node.depth}</dd>
              </div>
              <div className="fact">
                <dt>Parent</dt>
                <dd>
                  {node.parent === undefined || node.parent === "" ? (
                    "—"
                  ) : (
                    <a href={nodeHref(topicId(node.parent))}>{node.parent}</a>
                  )}
                </dd>
              </div>
            </>
          )}
          <div className="fact">
            <dt>{node.kind === "topic" ? "Own entries" : "Members"}</dt>
            <dd>{node.members ?? 0}</dd>
          </div>
          {node.kind === "topic" && (
            <div className="fact">
              <dt>Entries beneath</dt>
              <dd>{node.total}</dd>
            </div>
          )}
        </dl>
        {node.kind === "topic" ? (
          <>
            <NeighbourList title="Child topics" items={links_in.filter((item) => item.edge_kind === "parent")} />
            <NeighbourList title="Entries" items={links_out.filter((item) => item.edge_kind === "topic")} />
          </>
        ) : (
          <NeighbourList title="Members" items={links_out} />
        )}
      </div>
    );
  }

  return (
    <div className="stack">
      <h2>{node.name}</h2>
      <code>{node.id}</code>
      <dl className="facts">
        <div className="fact">
          <dt>Kind</dt>
          <dd>{node.kind}</dd>
        </div>
        <div className="fact">
          <dt>Project</dt>
          <dd>{node.project === "" ? "global" : node.project}</dd>
        </div>
        <div className="fact">
          <dt>Topics</dt>
          <dd>
            <TopicLinks slugs={node.topics} />
          </dd>
        </div>
        <div className="fact">
          <dt>Type</dt>
          <dd>{node.type === "" ? "—" : node.type}</dd>
        </div>
        <div className="fact">
          <dt>Description</dt>
          <dd>{node.description === "" ? "—" : node.description}</dd>
        </div>
        <div className="fact">
          <dt>Size</dt>
          <dd>
            {formatBytes(node.bytes)}, {node.lines} lines
          </dd>
        </div>
        <div className="fact">
          <dt>Last commit</dt>
          <dd>{formatUnixTime(node.last_commit)}</dd>
        </div>
        <div className="fact">
          <dt>Degree</dt>
          <dd>
            in {node.in_degree} / out {node.out_degree}
          </dd>
        </div>
        <div className="fact">
          <dt>Uses (90 days)</dt>
          <dd>{node.uses}</dd>
        </div>
        <div className="fact">
          <dt>Last used</dt>
          <dd>{node.last_used ?? "never"}</dd>
        </div>
        <div className="fact">
          <dt>Indexed</dt>
          <dd>{node.indexed ? "yes" : "no"}</dd>
        </div>
        <div className="fact">
          <dt>Scoped</dt>
          <dd>{node.scoped ? "yes" : "no"}</dd>
        </div>
      </dl>
      {broken.length > 0 && (
        <section aria-label="Broken links">
          <h3>Broken links</h3>
          <ul className="plain-list">
            {broken.map((target) => (
              <li key={target}>
                <code>{target}</code>
              </li>
            ))}
          </ul>
        </section>
      )}
      <NeighbourList title="Links out" items={links_out} />
      <NeighbourList title="Links in" items={links_in} />
      <div className="markdown">
        <Markdown>{content}</Markdown>
      </div>
    </div>
  );
};
