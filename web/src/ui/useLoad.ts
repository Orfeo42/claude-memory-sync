import { useCallback, useEffect, useEffectEvent, useState } from "react";
import type { DependencyList } from "react";
import { errorMessage } from "../api";

export type LoadState<T> =
  | { status: "loading" }
  | { status: "error"; message: string; retry: () => void }
  | { status: "ready"; data: T; reloading: boolean; reload: () => void };

type Outcome<T> =
  | { ok: true; request: number; data: T }
  | { ok: false; request: number; message: string };

const sameDeps = (first: DependencyList, second: DependencyList): boolean =>
  first.length === second.length &&
  first.every((value, index) => Object.is(value, second[index]));

export const useLoad = <T>(
  load: (signal: AbortSignal) => Promise<T>,
  deps: DependencyList,
): LoadState<T> => {
  const [request, setRequest] = useState({ deps, id: 0 });
  const [outcome, setOutcome] = useState<Outcome<T> | null>(null);
  const run = useEffectEvent(load);

  if (!sameDeps(request.deps, deps)) {
    setRequest({ deps, id: request.id + 1 });
  }

  const requestId = request.id;

  useEffect(() => {
    const controller = new AbortController();
    const start = async (): Promise<void> => {
      try {
        const data = await run(controller.signal);
        if (!controller.signal.aborted) {
          setOutcome({ ok: true, request: requestId, data });
        }
      } catch (error: unknown) {
        if (!controller.signal.aborted) {
          setOutcome({ ok: false, request: requestId, message: errorMessage(error) });
        }
      }
    };
    void start();
    return () => {
      controller.abort();
    };
  }, [requestId]);

  const reload = useCallback((): void => {
    setRequest((current) => ({ ...current, id: current.id + 1 }));
  }, []);

  if (outcome === null) {
    return { status: "loading" };
  }
  if (outcome.ok) {
    return {
      status: "ready",
      data: outcome.data,
      reloading: outcome.request !== requestId,
      reload,
    };
  }
  if (outcome.request !== requestId) {
    return { status: "loading" };
  }
  return { status: "error", message: outcome.message, retry: reload };
};
