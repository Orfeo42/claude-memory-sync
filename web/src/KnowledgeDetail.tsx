import { useEffect, useState } from "react";
import type { JSX } from "react";
import { ApiError, errorMessage, getGraphNode } from "./api";
import { NoteView } from "./NoteView";
import { TopicView } from "./TopicView";
import type { NodeDetail, TopicSummary } from "./types";

type KnowledgeDetailProps = {
  id: string;
  topics: readonly TopicSummary[];
};

type Loaded =
  | { id: string; state: "ready"; detail: NodeDetail }
  | { id: string; state: "missing" }
  | { id: string; state: "error"; message: string };

export const KnowledgeDetail = ({ id, topics }: KnowledgeDetailProps): JSX.Element => {
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [reloads, setReloads] = useState(0);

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
  }, [id, reloads]);

  if (loaded === null || loaded.id !== id) {
    return <p className="hint">Loading…</p>;
  }
  if (loaded.state === "missing") {
    return <p className="hint">Page not found.</p>;
  }
  if (loaded.state === "error") {
    return (
      <p className="error-text" role="alert">
        {loaded.message}
      </p>
    );
  }
  if (loaded.detail.node.kind === "topic") {
    return (
      <TopicView node={loaded.detail.node} page={loaded.detail.page} topics={topics} />
    );
  }
  return (
    <NoteView
      detail={loaded.detail}
      onReload={() => {
        setReloads((count) => count + 1);
      }}
    />
  );
};
