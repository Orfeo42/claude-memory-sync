import type { JSX } from "react";
import Markdown from "react-markdown";
import { ImprovePanel } from "./ImprovePanel";
import { stripFrontmatter } from "./format";
import { knowledgeHref, nodeHref, projectLabel } from "./graphStyle";
import type { NodeDetail } from "./types";

type NoteBodyProps = {
  content: string;
};

export const NoteBody = ({ content }: NoteBodyProps): JSX.Element => (
  <div className="markdown note-body">
    <Markdown>{stripFrontmatter(content)}</Markdown>
  </div>
);

type NoteViewProps = {
  detail: NodeDetail;
  onReload: () => void;
};

export const NoteView = ({ detail, onReload }: NoteViewProps): JSX.Element => {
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
        {node.topic_ids.length === 0
          ? "none"
          : node.topic_ids.map((id, index) => (
              <span key={id}>
                {index > 0 && ", "}
                <a href={knowledgeHref(id)}>{node.topics[index]}</a>
              </span>
            ))}
      </p>
      <NoteBody content={content} />
      <ImprovePanel key={node.id} path={node.id} onReload={onReload} />
    </article>
  );
};
