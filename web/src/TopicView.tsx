import type { JSX } from "react";
import { knowledgeHref, nodeHref, projectLabel, topicId } from "./graphStyle";
import { topicChain } from "./knowledgeTree";
import type { GraphNode, PageRef, TopicPage, TopicSummary } from "./types";

const EMPTY_PAGE: TopicPage = { related: [], facts: [], children: [], notes: [] };

type RefLinkProps = {
  item: PageRef;
};

const RefLink = ({ item }: RefLinkProps): JSX.Element => (
  <a href={knowledgeHref(item.id)}>{item.name}</a>
);

type TopicViewProps = {
  node: GraphNode;
  page: TopicPage | undefined;
  topics: readonly TopicSummary[];
};

export const TopicView = ({ node, page, topics }: TopicViewProps): JSX.Element => {
  const { related, facts, children, notes } = page ?? EMPTY_PAGE;
  const chain = topicChain(topics, node.name);

  return (
    <article className="stack knowledge-text">
      <header>
        <nav aria-label="Breadcrumb" className="breadcrumb">
          {chain.map((topic, index) => (
            <span key={topic.slug}>
              {index > 0 && " › "}
              {topic.slug === node.name ? (
                <span aria-current="page">{topic.slug}</span>
              ) : (
                <a href={knowledgeHref(topicId(topic.slug))}>{topic.slug}</a>
              )}
            </span>
          ))}
        </nav>
        <h2>{node.name}</h2>
        <p>{node.description}</p>
        <small>
          <a href={nodeHref(node.id)}>Open in graph</a>
        </small>
      </header>
      {facts.length === 0 ? (
        <p className="hint">No consolidated facts yet.</p>
      ) : (
        <section aria-label="Facts">
          <h3>Facts</h3>
          <ul>
            {facts.map((fact) => (
              <li key={fact.text}>
                <p>{fact.text}</p>
                <small className="hint">
                  Sources:{" "}
                  {fact.sources.map((source, index) => (
                    <span key={source.id}>
                      {index > 0 && ", "}
                      <RefLink item={source} />
                    </span>
                  ))}
                </small>
              </li>
            ))}
          </ul>
        </section>
      )}
      {children.length > 0 && (
        <section aria-label="Sub-topics">
          <h3>Sub-topics</h3>
          <ul>
            {children.map((child) => (
              <li key={child.id}>
                <RefLink item={child} /> {child.description}
              </li>
            ))}
          </ul>
        </section>
      )}
      {related.length > 0 && (
        <section aria-label="Related">
          <h3>Related</h3>
          <ul>
            {related.map((item) => (
              <li key={item.id}>
                <RefLink item={item} /> {item.reason}
              </li>
            ))}
          </ul>
        </section>
      )}
      {notes.length > 0 && (
        <section aria-label="Notes">
          <h3>Notes</h3>
          <ul>
            {notes.map((note) => (
              <li key={note.id}>
                <RefLink item={note} /> {note.description}{" "}
                <small className="hint">{note.project === "" ? "global" : projectLabel(note.project)}</small>
              </li>
            ))}
          </ul>
        </section>
      )}
    </article>
  );
};
