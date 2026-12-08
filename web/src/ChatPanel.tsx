import { useState } from "react";
import type { JSX, ReactNode } from "react";
import ReactMarkdown from "react-markdown";
import { MODELS } from "./types";
import type { ChatMessage, Model } from "./types";

type ChatPanelProps = {
  chat: readonly ChatMessage[];
  busy: boolean;
  model: Model;
  emptyHint: string;
  placeholder: string;
  onModelChange: (model: Model) => void;
  onSend: (message: string) => void;
  children?: ReactNode;
};

const isModel = (value: string): value is Model =>
  MODELS.some((model) => model === value);

export const ChatPanel = ({
  chat,
  busy,
  model,
  emptyHint,
  placeholder,
  onModelChange,
  onSend,
  children,
}: ChatPanelProps): JSX.Element => {
  const [draft, setDraft] = useState("");

  const send = (): void => {
    const message = draft.trim();
    if (message === "" || busy) {
      return;
    }
    setDraft("");
    onSend(message);
  };

  return (
    <div className="chat">
      <div className="chat-messages">
        {chat.length === 0 && <p className="hint">{emptyHint}</p>}
        {chat.map((message) => (
          <div key={message.id} className={`chat-message chat-${message.role}`}>
            <ReactMarkdown>{message.content}</ReactMarkdown>
          </div>
        ))}
        {busy && <p className="hint">Thinking…</p>}
      </div>
      <div className="chat-input">
        <select
          aria-label="Model"
          value={model}
          onChange={(event) => {
            if (isModel(event.target.value)) {
              onModelChange(event.target.value);
            }
          }}
          disabled={busy}
        >
          {MODELS.map((m) => (
            <option key={m} value={m}>
              {m}
            </option>
          ))}
        </select>
        <input
          aria-label="Message"
          value={draft}
          onChange={(event) => {
            setDraft(event.target.value);
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              send();
            }
          }}
          placeholder={placeholder}
          disabled={busy}
        />
        <button type="button" onClick={send} disabled={busy || draft.trim() === ""}>
          Send
        </button>
        {children}
      </div>
    </div>
  );
};
