import { useCallback, useEffect, useEffectEvent, useState } from "react";
import type { DependencyList } from "react";
import { errorMessage } from "../api";

export type LoadState<T> =
  | { status: "loading" }
  | { status: "error"; message: string; retry: () => void }
  | {
      status: "ready";
      data: T;
      reloading: boolean;
      reloadError: string | null;
      reload: () => void;
    };

type Outcome<T> = {
  request: number;
  generation: number;
  loaded: { data: T } | null;
  message: string | null;
};

const sameDeps = (first: DependencyList, second: DependencyList): boolean =>
  first.length === second.length &&
  first.every((value, index) => Object.is(value, second[index]));

export const useLoad = <T>(
  load: (signal: AbortSignal) => Promise<T>,
  deps: DependencyList,
): LoadState<T> => {
  const [request, setRequest] = useState({ deps, id: 0, generation: 0 });
  const [outcome, setOutcome] = useState<Outcome<T> | null>(null);
  const run = useEffectEvent(load);

  if (!sameDeps(request.deps, deps)) {
    setRequest({ deps, id: request.id + 1, generation: request.generation + 1 });
  }

  const requestId = request.id;
  const generation = request.generation;

  useEffect(() => {
    const controller = new AbortController();
    const start = async (): Promise<void> => {
      try {
        const data = await run(controller.signal);
        if (!controller.signal.aborted) {
          setOutcome({ request: requestId, generation, loaded: { data }, message: null });
        }
      } catch (error: unknown) {
        if (!controller.signal.aborted) {
          const message = errorMessage(error);
          setOutcome((previous) => ({
            request: requestId,
            generation,
            loaded: previous?.generation === generation ? previous.loaded : null,
            message,
          }));
        }
      }
    };
    void start();
    return () => {
      controller.abort();
    };
  }, [requestId, generation]);

  const reload = useCallback((): void => {
    setRequest((current) => ({ ...current, id: current.id + 1 }));
  }, []);

  if (outcome === null) {
    return { status: "loading" };
  }
  if (outcome.loaded !== null) {
    return {
      status: "ready",
      data: outcome.loaded.data,
      reloading: outcome.request !== requestId,
      reloadError: outcome.generation === generation ? outcome.message : null,
      reload,
    };
  }
  if (outcome.request !== requestId || outcome.message === null) {
    return { status: "loading" };
  }
  return { status: "error", message: outcome.message, retry: reload };
};
