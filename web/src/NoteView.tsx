import type { JSX } from "react";
import Markdown from "react-markdown";
import { stripFrontmatter } from "./format";
import { knowledgeHref, nodeHref, projectLabel, topicId } from "./graphStyle";
import type { NodeDetail } from "./types";

type NoteViewProps = {
  detail: NodeDetail;
};

export const NoteView = ({ detail }: NoteViewProps): JSX.Element => {
  const { node, content } = detail;

  return (
    <article className="stack knowledge-text">
      <header>
        <h2>{node.name}</h2>
        <p>{node.description}</p>
        <small>
          {node.project === "" ? "global" : projectLabel(node.project)} ·{" "}
          <a href={nodeHref(node.id)}>Open in graph</a>
        </small>
      </header>
      <p>
        Topics:{" "}
        {node.topics.length === 0
          ? "none"
          : node.topics.map((slug, index) => (
              <span key={slug}>
                {index > 0 && ", "}
                <a href={knowledgeHref(topicId(slug))}>{slug}</a>
              </span>
            ))}
      </p>
      <div className="markdown note-body">
        <Markdown>{stripFrontmatter(content)}</Markdown>
      </div>
    </article>
  );
};
