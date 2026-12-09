import { useState } from "react";
import type { JSX } from "react";
import ReactMarkdown from "react-markdown";
import { ChatPanel } from "./ChatPanel";
import { formatTime } from "./format";
import type { ChatMessage, Model, ProposalDetail as Detail } from "./types";

type Props = {
  detail: Detail | null;
  busy: boolean;
  chat: readonly ChatMessage[];
  chatBusy: boolean;
  model: Model;
  onApprove: (reason: string) => void;
  onReject: (reason: string) => void;
  onRetry: () => void;
  onModelChange: (model: Model) => void;
  onSend: (message: string) => void;
  onApplyRevision: () => void;
};

export const ProposalDetail = ({
  detail,
  busy,
  chat,
  chatBusy,
  model,
  onApprove,
  onReject,
  onRetry,
  onModelChange,
  onSend,
  onApplyRevision,
}: Props): JSX.Element => {
  const [reason, setReason] = useState("");

  if (detail === null) {
    return (
      <div className="detail-pane">
        <p className="hint">Select a proposal to review it.</p>
      </div>
    );
  }

  const { proposal, events } = detail;
  const files = proposal.files ?? [];
  const isPending = proposal.status === "pending";
  const lastAssistant = [...chat].reverse().find((m) => m.role === "assistant");
  const canApply =
    isPending &&
    !chatBusy &&
    lastAssistant !== undefined &&
    lastAssistant.content.includes("===FILE:");

  return (
    <div className="detail-pane">
      <div className="detail-header">
        <h3>
          {proposal.name}{" "}
          <span className={`badge kind-${proposal.kind}`}>{proposal.kind}</span>{" "}
          <span className="badge">{proposal.status}</span>
        </h3>
        <small>
          {proposal.source_flow} — {formatTime(proposal.created_at)}
        </small>
        {proposal.error !== null && proposal.error !== undefined && (
          <p className="error-text">{proposal.error}</p>
        )}
      </div>
      <div className="markdown">
        {files.map((file) => (
          <div key={file.target_path}>
            <p>
              <strong>
                <code>{file.target_path}</code>
              </strong>
              {file.delete === true && (
                <>
                  {" "}
                  <span className="badge kind-archived">Deleted</span>
                </>
              )}
            </p>
            {file.delete === true ? (
              <p className="hint">
                This file is removed when the proposal is applied.
              </p>
            ) : file.target_path.endsWith(".md") ? (
              <ReactMarkdown>{file.content}</ReactMarkdown>
            ) : (
              <pre>
                <code>{file.content}</code>
              </pre>
            )}
          </div>
        ))}
        <details>
          <summary>History ({events.length})</summary>
          <ul className="events">
            {events.map((event) => (
              <li key={event.id}>
                <small>
                  {formatTime(event.at)} — {event.from_status ?? "∅"} →{" "}
                  {event.to_status} by {event.actor}
                  {event.note !== null &&
                  event.note !== undefined &&
                  event.note !== ""
                    ? ` — ${event.note}`
                    : ""}
                </small>
              </li>
            ))}
          </ul>
        </details>
      </div>
      {isPending && (
        <div className="actions">
          <input
            aria-label="Reason"
            value={reason}
            onChange={(event) => {
              setReason(event.target.value);
            }}
            placeholder="Reason (optional)"
            disabled={busy}
          />
          <button
            type="button"
            className="primary"
            onClick={() => {
              onApprove(reason.trim());
            }}
            disabled={busy}
          >
            Approve
          </button>
          <button
            type="button"
            className="danger"
            onClick={() => {
              onReject(reason.trim());
            }}
            disabled={busy}
          >
            Reject
          </button>
        </div>
      )}
      {proposal.status === "failed" && (
        <div className="actions">
          <button
            type="button"
            className="primary"
            onClick={onRetry}
            disabled={busy}
          >
            Retry
          </button>
        </div>
      )}
      {isPending && (
        <ChatPanel
          chat={chat}
          busy={chatBusy}
          model={model}
          emptyHint="Discuss this proposal with the model — ask for changes, then apply its revision to the proposal files before approving."
          placeholder="Ask for changes or clarifications…"
          onModelChange={onModelChange}
          onSend={onSend}
        >
          {canApply && (
            <button
              type="button"
              className="primary"
              onClick={onApplyRevision}
              disabled={busy}
            >
              Apply revision
            </button>
          )}
        </ChatPanel>
      )}
    </div>
  );
};
