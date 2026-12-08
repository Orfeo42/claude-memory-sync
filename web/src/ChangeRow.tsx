import { useState } from "react";
import type { JSX } from "react";
import { errorMessage, getChange, undoChange } from "./api";
import { formatTime } from "./format";
import type { Change } from "./types";

type Props = {
  change: Change;
  showRun: boolean;
  onChanged: (change: Change) => void;
};

const SHORT_SHA_LENGTH = 7;

export const ChangeRow = ({
  change,
  showRun,
  onChanged,
}: Props): JSX.Element => {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [diffOpen, setDiffOpen] = useState(false);
  const [diff, setDiff] = useState<string | null>(null);
  const [diffError, setDiffError] = useState<string | null>(null);

  const toggleDiff = async (): Promise<void> => {
    const opening = !diffOpen;
    setDiffOpen(opening);
    if (!opening || diff !== null) {
      return;
    }
    setDiffError(null);
    try {
      setDiff((await getChange(change.id)).diff);
    } catch (loadError: unknown) {
      setDiffError(errorMessage(loadError));
    }
  };

  const undo = async (): Promise<void> => {
    setBusy(true);
    setError(null);
    try {
      onChanged(await undoChange(change.id));
      setConfirming(false);
    } catch (undoError: unknown) {
      setError(errorMessage(undoError));
    }
    setBusy(false);
  };

  const undone = change.undone_at !== null && change.undone_at !== undefined;

  return (
    <li>
      <div>
        <span className={`badge kind-${change.kind}`}>{change.kind}</span>{" "}
        <strong>{change.summary}</strong>
      </div>
      <p className="hint">{change.reason}</p>
      <ul className="change-paths">
        {change.paths.map((path) => (
          <li key={path}>
            <code>{path}</code>
          </li>
        ))}
      </ul>
      <small>
        {change.flow} — {formatTime(change.created_at)} —{" "}
        <code>{change.commit_sha.slice(0, SHORT_SHA_LENGTH)}</code>
        {showRun && (
          <>
            {" — "}
            <a href={`#/runs/${encodeURIComponent(change.run_id)}`}>run</a>
          </>
        )}
      </small>
      <div>
        <button
          type="button"
          aria-expanded={diffOpen}
          onClick={() => {
            void toggleDiff();
          }}
        >
          Show diff
        </button>
      </div>
      {diffOpen && diff === null && diffError === null && (
        <p className="hint">Loading…</p>
      )}
      {diffOpen && diff !== null && (
        <pre>{diff === "" ? "No diff available" : diff}</pre>
      )}
      {diffOpen && diffError !== null && (
        <p className="error-text" role="alert">
          {diffError}
        </p>
      )}
      {undone && (
        <p className="hint">undone {formatTime(change.undone_at)}</p>
      )}
      {!undone && !confirming && (
        <div>
          <button
            type="button"
            onClick={() => {
              setConfirming(true);
            }}
          >
            Undo
          </button>
        </div>
      )}
      {!undone && confirming && (
        <div className="inline-form">
          <button
            type="button"
            className="primary"
            disabled={busy}
            onClick={() => {
              void undo();
            }}
          >
            Confirm undo
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => {
              setConfirming(false);
              setError(null);
            }}
          >
            Cancel
          </button>
        </div>
      )}
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
    </li>
  );
};
