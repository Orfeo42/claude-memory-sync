import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getGraphReport } from "./api";
import { KnowledgeDetail } from "./KnowledgeDetail";
import { KnowledgeTree } from "./KnowledgeTree";
import { knowledgeHref, topicId, topicSlug } from "./graphStyle";
import type { TopicSummary } from "./types";

type KnowledgePageProps = {
  selectedId: string | null;
};

type RootsProps = {
  topics: readonly TopicSummary[];
};

const Roots = ({ topics }: RootsProps): JSX.Element => (
  <div className="stack knowledge-text">
    <h2>Knowledge</h2>
    <p className="hint">Pick a topic in the tree to read its page.</p>
    <ul>
      {topics
        .filter((topic) => topic.depth === 0)
        .map((topic) => (
          <li key={topic.slug}>
            <a href={knowledgeHref(topicId(topic.slug))}>{topic.slug}</a>{" "}
            {topic.description}
          </li>
        ))}
    </ul>
  </div>
);

export const KnowledgePage = ({ selectedId }: KnowledgePageProps): JSX.Element => {
  const [topics, setTopics] = useState<TopicSummary[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        const report = await getGraphReport(controller.signal);
        setTopics(report.topics);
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
  }, []);

  if (error !== null) {
    return (
      <p className="error-text" role="alert">
        {error}
      </p>
    );
  }
  if (topics === null) {
    return <p className="hint">Loading…</p>;
  }

  return (
    <div className="knowledge">
      <KnowledgeTree
        topics={topics}
        selectedSlug={selectedId === null ? null : topicSlug(selectedId)}
      />
      <div className="knowledge-main">
        {selectedId === null ? (
          <Roots topics={topics} />
        ) : (
          <KnowledgeDetail id={selectedId} topics={topics} />
        )}
      </div>
    </div>
  );
};
