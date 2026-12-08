import { useRef, useState } from "react";
import type { JSX } from "react";
import {
  ApiError,
  chatLibraryFile,
  errorMessage,
  reviseLibraryFile,
  saveLibraryFile,
} from "./api";
import { ChatPanel } from "./ChatPanel";
import type { ChatMessage, LibraryRevision, Model } from "./types";

const HTTP_CONFLICT = 409;

type ImprovePanelProps = {
  path: string;
  onReload: () => void;
};

type Problem = {
  message: string;
  conflict: boolean;
};

export const ImprovePanel = ({
  path,
  onReload,
}: ImprovePanelProps): JSX.Element => {
  const [chat, setChat] = useState<readonly ChatMessage[]>([]);
  const [model, setModel] = useState<Model>("sonnet");
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState<LibraryRevision | null>(null);
  const [saved, setSaved] = useState(false);
  const [problem, setProblem] = useState<Problem | null>(null);
  const nextId = useRef(1);

  const turns = chat.map(({ role, content }) => ({ role, content }));

  const send = async (message: string): Promise<void> => {
    const userId = nextId.current++;
    setChat([...chat, { id: userId, role: "user", content: message }]);
    setBusy(true);
    setProblem(null);
    setSaved(false);
    try {
      const reply = await chatLibraryFile(path, message, model, turns);
      const replyId = nextId.current++;
      setChat((current) => [
        ...current,
        { id: replyId, role: "assistant", content: reply },
      ]);
    } catch (chatError: unknown) {
      setProblem({ message: errorMessage(chatError), conflict: false });
    }
    setBusy(false);
  };

  const draftRevision = async (): Promise<void> => {
    setBusy(true);
    setProblem(null);
    setSaved(false);
    try {
      setRevision(await reviseLibraryFile(path, model, turns));
    } catch (draftError: unknown) {
      setProblem({ message: errorMessage(draftError), conflict: false });
    }
    setBusy(false);
  };

  const save = async (): Promise<void> => {
    if (revision === null) {
      return;
    }
    setBusy(true);
    setProblem(null);
    try {
      await saveLibraryFile(path, revision.content, revision.base_sha256);
      setRevision(null);
      setSaved(true);
      onReload();
    } catch (saveError: unknown) {
      setProblem({
        message: errorMessage(saveError),
        conflict:
          saveError instanceof ApiError && saveError.status === HTTP_CONFLICT,
      });
    }
    setBusy(false);
  };

  return (
    <section className="stack" aria-label="Improve with Claude">
      <h3>Improve with Claude</h3>
      <ChatPanel
        chat={chat}
        busy={busy}
        model={model}
        emptyHint="Describe what to change in this file, then draft a revision."
        placeholder="Ask for changes or clarifications…"
        onModelChange={setModel}
        onSend={(message) => {
          void send(message);
        }}
      >
        <button
          type="button"
          className="primary"
          disabled={busy || chat.length === 0}
          onClick={() => {
            void draftRevision();
          }}
        >
          Draft revision
        </button>
      </ChatPanel>
      {revision !== null && (
        <div className="stack">
          <pre>{revision.diff}</pre>
          <div className="actions">
            <button
              type="button"
              className="primary"
              disabled={busy}
              onClick={() => {
                void save();
              }}
            >
              Save this version
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setRevision(null);
              }}
            >
              Discard
            </button>
          </div>
        </div>
      )}
      {saved && (
        <p className="status-text" role="status">
          Saved. <a href="#/changes">See it in Changes</a>
        </p>
      )}
      {problem !== null && (
        <div>
          <p className="error-text" role="alert">
            {problem.message}
          </p>
          {problem.conflict && (
            <button
              type="button"
              onClick={() => {
                setRevision(null);
                setProblem(null);
                onReload();
              }}
            >
              Reload file
            </button>
          )}
        </div>
      )}
    </section>
  );
};
