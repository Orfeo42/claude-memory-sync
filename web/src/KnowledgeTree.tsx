import { useState } from "react";
import type { JSX } from "react";
import { isTopicOpen, visibleTopics } from "./knowledgeTree";
import type { Toggled } from "./knowledgeTree";
import { knowledgeHref, topicId } from "./graphStyle";
import type { TopicSummary } from "./types";

type KnowledgeTreeProps = {
  topics: readonly TopicSummary[];
  selectedSlug: string | null;
};

export const KnowledgeTree = ({
  topics,
  selectedSlug,
}: KnowledgeTreeProps): JSX.Element => {
  const [filter, setFilter] = useState("");
  const [toggled, setToggled] = useState<Toggled>({});
  const filtering = filter.trim() !== "";
  const shown = visibleTopics(topics, filter, toggled, selectedSlug);

  return (
    <nav className="knowledge-tree" aria-label="Topics">
      <input
        type="search"
        placeholder="Filter topics"
        aria-label="Filter topics"
        value={filter}
        onChange={(event) => {
          setFilter(event.target.value);
        }}
      />
      {shown.length === 0 ? (
        <p className="hint">No topics.</p>
      ) : (
        <ul className="plain-list">
          {shown.map((topic) => {
            const open = isTopicOpen(topics, topic, toggled, selectedSlug);
            return (
              <li
                key={topic.slug}
                data-depth={topic.depth}
                style={{ paddingLeft: `${String(topic.depth)}rem` }}
              >
                {topic.children > 0 && !filtering ? (
                  <button
                    type="button"
                    className="link-button"
                    aria-expanded={open}
                    aria-label={`${open ? "Collapse" : "Expand"} ${topic.slug}`}
                    onClick={() => {
                      setToggled({ ...toggled, [topic.slug]: !open });
                    }}
                  >
                    {open ? "▾" : "▸"}
                  </button>
                ) : (
                  <span className="tree-spacer" />
                )}
                <a
                  href={knowledgeHref(topicId(topic.slug))}
                  aria-current={topic.slug === selectedSlug ? "page" : undefined}
                >
                  {topic.slug}
                </a>{" "}
                <small>{topic.total}</small>
              </li>
            );
          })}
        </ul>
      )}
    </nav>
  );
};
