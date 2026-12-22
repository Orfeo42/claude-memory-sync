import { useEffect, useEffectEvent, useRef } from "react";

export const useAutoReload = (reload: (() => void) | null, intervalMs: number): void => {
  const lastReload = useRef<number | null>(null);
  const active = reload !== null;
  const fire = useEffectEvent(() => {
    lastReload.current = Date.now();
    reload?.();
  });

  useEffect(() => {
    lastReload.current ??= Date.now();
    if (!active) {
      return undefined;
    }
    let timer: number | undefined;
    const stop = (): void => {
      window.clearInterval(timer);
      timer = undefined;
    };
    const start = (): void => {
      stop();
      if (document.visibilityState === "visible") {
        timer = window.setInterval(() => {
          if (document.visibilityState === "visible") {
            fire();
          }
        }, intervalMs);
      }
    };
    const onVisibility = (): void => {
      const overdue = Date.now() - (lastReload.current ?? 0) >= intervalMs;
      if (document.visibilityState === "visible" && overdue) {
        fire();
      }
      start();
    };
    start();
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      stop();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [active, intervalMs]);
};
