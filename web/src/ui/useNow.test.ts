import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useNow } from "./useNow";

const START = new Date("2026-11-02T09:00:03Z");
const ROUNDED_START = new Date("2026-11-02T09:00:00Z").getTime();
const TICK_MS = 10_000;

describe("useNow", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("returns the time rounded down to the tick and advances with it", () => {
    const { result } = renderHook(() => useNow());
    expect(result.current).toBe(ROUNDED_START);
    act(() => {
      vi.advanceTimersByTime(TICK_MS);
    });
    expect(result.current).toBe(ROUNDED_START + TICK_MS);
  });

  it("stops its timer on unmount", () => {
    const { unmount } = renderHook(() => useNow());
    expect(vi.getTimerCount()).toBe(1);
    unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});
