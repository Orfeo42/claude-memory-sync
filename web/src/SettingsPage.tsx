import { useCallback, useEffect, useState } from "react";
import type { JSX } from "react";
import { errorMessage, getSettings } from "./api";
import { ParamRow } from "./ParamRow";
import { SyncMachinesTable } from "./SyncMachines";
import { TokenForm } from "./TokenForm";
import type { Param, Settings, TokenStatus } from "./types";

type Props = {
  onParamSaved?: (param: Param) => void;
};

export const SettingsPage = ({ onParamSaved }: Props): JSX.Element => {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [machinesKey, setMachinesKey] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const load = async (): Promise<void> => {
      try {
        setSettings(await getSettings(controller.signal));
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
  }, []);

  const onParamChanged = useCallback(
    (param: Param): void => {
      onParamSaved?.(param);
      if (param.key.startsWith("sync_")) {
        setMachinesKey((key) => key + 1);
      }
      setSettings((current) =>
        current === null
          ? current
          : {
              ...current,
              params: current.params.map((p) =>
                p.key === param.key ? param : p,
              ),
            },
      );
    },
    [onParamSaved],
  );

  const onTokenChanged = useCallback((token: TokenStatus): void => {
    setSettings((current) => (current === null ? current : { ...current, token }));
  }, []);

  const syncParams =
    settings?.params.filter((param) => param.key.startsWith("sync_")) ?? [];
  const generalParams =
    settings?.params.filter((param) => !param.key.startsWith("sync_")) ?? [];

  return (
    <div className="stack">
      <h2>Settings</h2>
      {error !== null && (
        <p className="error-text" role="alert">
          {error}
        </p>
      )}
      {settings === null && error === null && <p className="hint">Loading…</p>}
      {settings !== null && (
        <>
          {generalParams.length === 0 && (
            <p className="hint">No parameters.</p>
          )}
          <ul className="plain-list">
            {generalParams.map((param) => (
              <ParamRow
                key={param.key}
                param={param}
                onChanged={onParamChanged}
              />
            ))}
          </ul>
          <h3>Sync</h3>
          <ul className="plain-list">
            {syncParams.map((param) => (
              <ParamRow
                key={param.key}
                param={param}
                onChanged={onParamChanged}
              />
            ))}
          </ul>
          <SyncMachinesTable reloadKey={machinesKey} />
          <TokenForm token={settings.token} onChanged={onTokenChanged} />
        </>
      )}
    </div>
  );
};
