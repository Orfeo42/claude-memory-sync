import { useEffect, useState } from "react";
import type { JSX } from "react";
import {
  errorMessage,
  getSyncMachines,
  issueMachineToken,
  revokeMachineAccess,
} from "./api";
import { formatTime } from "./format";
import { IssuedTokenPanel } from "./IssuedTokenPanel";
import type {
  SyncAccess,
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

type PendingAction = {
  kind: "rotate" | "revoke";
  machine: string;
  accessId: string;
};

type IssuedView = {
  machine: string;
  token: string;
};

const accessLabel = (access: SyncAccess | null): string => {
  if (access === null) {
    return "No token";
  }
  if (access.revoked_at !== null) {
    return `Revoked ${formatTime(access.revoked_at)}`;
  }
  return `Active since ${formatTime(access.rotated_at ?? access.created_at)}`;
};

const isActive = (access: SyncAccess | null): access is SyncAccess =>
  access !== null && access.revoked_at === null;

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
  const [actionError, setActionError] = useState<string | null>(null);
  const [localReload, setLocalReload] = useState(0);
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [issued, setIssued] = useState<IssuedView | null>(null);
  const [busy, setBusy] = useState(false);
  const [newName, setNewName] = useState("");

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
  }, [reloadKey, localReload]);

  const issue = async (name: string): Promise<void> => {
    setBusy(true);
    setActionError(null);
    try {
      const result = await issueMachineToken(name);
      setIssued({ machine: name, token: result.token });
      setPending(null);
      setNewName("");
      setLocalReload((key) => key + 1);
    } catch (issueError: unknown) {
      setActionError(errorMessage(issueError));
    }
    setBusy(false);
  };

  const revoke = async (accessId: string): Promise<void> => {
    setBusy(true);
    setActionError(null);
    try {
      await revokeMachineAccess(accessId);
      setPending(null);
      setLocalReload((key) => key + 1);
    } catch (revokeError: unknown) {
      setActionError(errorMessage(revokeError));
    }
    setBusy(false);
  };

  const addMachine = (): void => {
    const name = newName.trim();
    const existing = data?.machines.find((machine) => machine.id === name);
    if (existing !== undefined && isActive(existing.access)) {
      setPending({
        kind: "rotate",
        machine: name,
        accessId: existing.access.id,
      });
      return;
    }
    void issue(name);
  };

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
      {issued !== null && (
        <IssuedTokenPanel
          machine={issued.machine}
          token={issued.token}
          onClose={() => {
            setIssued(null);
          }}
        />
      )}
      <div className="inline-form">
        <input
          type="text"
          aria-label="Machine name"
          autoComplete="off"
          value={newName}
          onChange={(event) => {
            setNewName(event.target.value);
          }}
          disabled={busy}
        />
        <button
          type="button"
          disabled={busy || newName.trim() === ""}
          onClick={addMachine}
        >
          Add machine
        </button>
      </div>
      {pending !== null && (
        <div
          className="confirm"
          role="alertdialog"
          aria-label="Confirm token change"
        >
          <p>
            {pending.kind === "rotate"
              ? `Issue a new token for ${pending.machine}? The current token stops working.`
              : `Revoke the token of ${pending.machine}? It stops working and the machine can no longer sync.`}
          </p>
          <div className="actions">
            <button
              type="button"
              className="danger"
              disabled={busy}
              onClick={() => {
                if (pending.kind === "rotate") {
                  void issue(pending.machine);
                } else {
                  void revoke(pending.accessId);
                }
              }}
            >
              {pending.kind === "rotate"
                ? "Confirm new token"
                : "Confirm revoke"}
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setPending(null);
              }}
            >
              Cancel
            </button>
          </div>
        </div>
      )}
      {actionError !== null && (
        <p className="error-text" role="alert">
          {actionError}
        </p>
      )}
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
                  <th scope="col">Access</th>
                  <th scope="col">Agent lists</th>
                  <th scope="col">Conflict</th>
                  <th scope="col">Sent</th>
                  <th scope="col">Received, not used</th>
                  <th scope="col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {data.machines.map((machine) => {
                  const active = isActive(machine.access)
                    ? machine.access
                    : null;
                  return (
                    <tr key={machine.id}>
                      <td>{machine.id}</td>
                      <td>
                        {machine.last_push === null
                          ? "Never"
                          : formatTime(machine.last_push)}
                      </td>
                      <td>{accessLabel(machine.access)}</td>
                      <td>
                        {machine.has_lists ? "Yes" : "Old agent — no lists"}
                      </td>
                      <td>{machine.lists?.conflict ?? "-"}</td>
                      <td>{machine.sent}</td>
                      <td>
                        <UnusedCell machine={machine} />
                      </td>
                      <td>
                        <div className="actions">
                          <button
                            type="button"
                            aria-label={`New token for ${machine.id}`}
                            disabled={busy}
                            onClick={() => {
                              if (active !== null) {
                                setPending({
                                  kind: "rotate",
                                  machine: machine.id,
                                  accessId: active.id,
                                });
                              } else {
                                void issue(machine.id);
                              }
                            }}
                          >
                            New token
                          </button>
                          {active !== null && (
                            <button
                              type="button"
                              aria-label={`Revoke ${machine.id}`}
                              disabled={busy}
                              onClick={() => {
                                setPending({
                                  kind: "revoke",
                                  machine: machine.id,
                                  accessId: active.id,
                                });
                              }}
                            >
                              Revoke
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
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
