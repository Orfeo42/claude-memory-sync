import { useSyncExternalStore } from "react";

const TICK_MS = 10_000;

const subscribe = (onTick: () => void): (() => void) => {
  const timer = window.setInterval(onTick, TICK_MS);
  return () => {
    window.clearInterval(timer);
  };
};

const currentTick = (): number => Math.floor(Date.now() / TICK_MS) * TICK_MS;

export const useNow = (): number => useSyncExternalStore(subscribe, currentTick);
