import { useCallback, useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, listChanges } from "./api";
import { ChangeRow } from "./ChangeRow";
import type { Change } from "./types";

const PAGE_SIZE = 100;

const FILTERS = ["all", "active", "undone"] as const;
type Filter = (typeof FILTERS)[number];

const UNDONE_PARAM = {
  all: {},
  active: { undone: false },
  undone: { undone: true },
} as const;

const isFilter = (value: string): value is Filter =>
  FILTERS.some((filter) => filter === value);

export const ChangesPage = (): JSX.Element => {
  const [filter, setFilter] = useState<Filter>("all");
  const [changes, setChanges] = useState<readonly Change[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setChanges(
          await listChanges(
            { limit: PAGE_SIZE, ...UNDONE_PARAM[filter] },
            controller.signal,
          ),
        );
        setError(null);
      } catch (loadError: unknown) {
        if (controller.signal.aborted) {
          return;
        }
        setError(errorMessage(loadError));
      }
      setLoading(false);
    };
    void load();
    return () => {
      controller.abort();
    };
  }, [filter]);

  const onChanged = useCallback((updated: Change): void => {
    setChanges((current) =>
      current.map((item) => (item.id === updated.id ? updated : item)),
    );
  }, []);

  return (
    <div className="stack">
      <h2>Changes</h2>
      <div className="inline-form">
        <label>
          Show{" "}
          <select
            value={filter}
            onChange={(event) => {
              if (isFilter(event.target.value)) {
                setLoading(true);
                setFilter(event.target.value);
              }
            }}
          >
            {FILTERS.map((item) => (
              <option key={item} value={item}>
                {item}
              </option>
            ))}
          </select>
        </label>
      </div>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {loading && <p className="hint">Loading…</p>}
      {!loading && changes.length === 0 && (
        <p className="hint">No changes found.</p>
      )}
      {changes.length > 0 && (
        <ul className="plain-list">
          {changes.map((change) => (
            <ChangeRow
              key={change.id}
              change={change}
              showRun
              onChanged={onChanged}
            />
          ))}
        </ul>
      )}
    </div>
  );
};
