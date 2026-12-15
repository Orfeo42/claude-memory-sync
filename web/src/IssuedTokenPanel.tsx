import { useState } from "react";
import type { JSX } from "react";
import { errorMessage } from "./api";

type Props = {
  machine: string;
  token: string;
  onClose: () => void;
};

export const IssuedTokenPanel = ({
  machine,
  token,
  onClose,
}: Props): JSX.Element => {
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(token);
      setCopied(true);
      setError(null);
    } catch (copyError: unknown) {
      setError(errorMessage(copyError));
    }
  };

  return (
    <div className="confirm" role="dialog" aria-label="New machine token">
      <p>{`Token for ${machine}`}</p>
      <pre aria-label="Token">{token}</pre>
      <p className="hint">
        This token is shown only once. Set it as <code>MEMORY_TOKEN</code> on
        that machine.
      </p>
      <div className="actions">
        <button
          type="button"
          onClick={() => {
            void copy();
          }}
        >
          {copied ? "Copied" : "Copy token"}
        </button>
        <button type="button" onClick={onClose}>
          Close
        </button>
      </div>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
    </div>
  );
};
