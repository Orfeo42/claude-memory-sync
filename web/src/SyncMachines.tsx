import { useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getSyncMachines } from "./api";
import { formatTime } from "./format";
import type {
  SyncMachine,
  SyncMachines as SyncMachinesData,
  SyncPatterns,
  SyncRoot,
} from "./types";

type Props = {
  reloadKey: number;
};

const PatternList = ({
  title,
  patterns,
}: {
  title: string;
  patterns: SyncPatterns;
}): JSX.Element => (
  <div>
    <strong>{title}</strong>
    <p>
      Include:{" "}
      {patterns.include.length === 0
        ? "none"
        : patterns.include.map((pattern) => (
            <code key={pattern}>{pattern} </code>
          ))}
    </p>
    <p>
      Exclude:{" "}
      {patterns.exclude.length === 0
        ? "none"
        : patterns.exclude.map((pattern) => (
            <code key={pattern}>{pattern} </code>
          ))}
    </p>
  </div>
);

const RootBlock = ({ root }: { root: SyncRoot }): JSX.Element => (
  <div>
    <strong>{root.name}</strong>
    <p>
      Kind: {root.kind} — Path: <code>{root.path}</code>
    </p>
    <PatternList title="Send" patterns={root.send} />
    <PatternList title="Receive" patterns={root.receive} />
  </div>
);

const UnusedCell = ({ machine }: { machine: SyncMachine }): JSX.Element => {
  if (machine.unused === 0) {
    return <>0</>;
  }
  const hidden = machine.unused - machine.unused_sample.length;
  return (
    <details>
      <summary>{machine.unused}</summary>
      <ul className="plain-list">
        {machine.unused_sample.map((path) => (
          <li key={path}>
            <code>{path}</code>
          </li>
        ))}
      </ul>
      {hidden > 0 && <p className="hint">{`and ${String(hidden)} more`}</p>}
    </details>
  );
};

export const SyncMachinesTable = ({ reloadKey }: Props): JSX.Element => {
  const [data, setData] = useState<SyncMachinesData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setData(await getSyncMachines(controller.signal));
        setError(null);
      } catch (loadError: unknown) {
        if (!controller.signal.aborted) {
          setError(errorMessage(loadError));
        }
      }
    };
    void load();
    return () => {
      controller.abort();
    };
  }, [reloadKey]);

  return (
    <div className="stack">
      <h3>Machines</h3>
      <p className="hint">
        Each machine decides what it sends and receives in its own config file;
        this page only shows it.
      </p>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {data === null && error === null && <p className="hint">Loading…</p>}
      {data !== null && data.machines.length === 0 && (
        <p className="hint">No machines.</p>
      )}
      {data !== null && data.machines.length > 0 && (
        <>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th scope="col">Machine</th>
                  <th scope="col">Last push</th>
                  <th scope="col">Agent lists</th>
                  <th scope="col">Conflict</th>
                  <th scope="col">Sent</th>
                  <th scope="col">Received, not used</th>
                </tr>
              </thead>
              <tbody>
                {data.machines.map((machine) => (
                  <tr key={machine.id}>
                    <td>{machine.id}</td>
                    <td>{formatTime(machine.last_push)}</td>
                    <td>{machine.has_lists ? "Yes" : "Old agent — no lists"}</td>
                    <td>{machine.lists?.conflict ?? "-"}</td>
                    <td>{machine.sent}</td>
                    <td>
                      <UnusedCell machine={machine} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {data.machines.map(
            (machine) =>
              machine.lists !== undefined && (
                <details key={machine.id}>
                  <summary>{`${machine.id} lists`}</summary>
                  {machine.lists.roots.length === 0 && (
                    <p className="hint">No roots configured</p>
                  )}
                  {machine.lists.roots.map((root) => (
                    <RootBlock key={root.name} root={root} />
                  ))}
                </details>
              ),
          )}
        </>
      )}
    </div>
  );
};
