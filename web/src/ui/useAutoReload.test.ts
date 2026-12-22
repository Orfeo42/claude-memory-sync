import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useAutoReload } from "./useAutoReload";

const INTERVAL_MS = 1000;
const HALF_MS = INTERVAL_MS / 2;
const SEVERAL_MS = 5 * INTERVAL_MS;

const advance = (ms: number): void => {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
};

const show = (state: DocumentVisibilityState): void => {
  vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
  act(() => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
};

describe("useAutoReload", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("reloads every interval", () => {
    const reload = vi.fn();
    renderHook(() => {
      useAutoReload(reload, INTERVAL_MS);
    });
    advance(INTERVAL_MS);
    advance(INTERVAL_MS);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("does nothing without a reload function", () => {
    renderHook(() => {
      useAutoReload(null, INTERVAL_MS);
    });
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stops while the tab is hidden", () => {
    const reload = vi.fn();
    renderHook(() => {
      useAutoReload(reload, INTERVAL_MS);
    });
    show("hidden");
    advance(SEVERAL_MS);
    expect(reload).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("reloads at once when the tab comes back after more than an interval", () => {
    const reload = vi.fn();
    renderHook(() => {
      useAutoReload(reload, INTERVAL_MS);
    });
    show("hidden");
    advance(SEVERAL_MS);
    show("visible");
    expect(reload).toHaveBeenCalledOnce();
    advance(INTERVAL_MS);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("does not reload at once when the tab comes back early", () => {
    const reload = vi.fn();
    renderHook(() => {
      useAutoReload(reload, INTERVAL_MS);
    });
    show("hidden");
    advance(HALF_MS);
    show("visible");
    expect(reload).not.toHaveBeenCalled();
  });

  it("stops on unmount", () => {
    const reload = vi.fn();
    const { unmount } = renderHook(() => {
      useAutoReload(reload, INTERVAL_MS);
    });
    unmount();
    advance(SEVERAL_MS);
    expect(reload).not.toHaveBeenCalled();
  });
});
