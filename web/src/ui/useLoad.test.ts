import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useLoad } from "./useLoad";

describe("useLoad", () => {
  it("goes from loading to ready and keeps the data while reloading", async () => {
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>();
    load.mockResolvedValueOnce("one").mockResolvedValueOnce("two");
    const { result } = renderHook(() => useLoad(load, []));
    expect(result.current.status).toBe("loading");
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "one", reloading: false });
    });
    act(() => {
      if (result.current.status === "ready") {
        result.current.reload();
      }
    });
    expect(result.current).toMatchObject({ status: "ready", data: "one", reloading: true });
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "two", reloading: false });
    });
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("reports an error and retries", async () => {
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>();
    load.mockRejectedValueOnce(new Error("down")).mockResolvedValueOnce("up");
    const { result } = renderHook(() => useLoad(load, []));
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "error", message: "down" });
    });
    act(() => {
      if (result.current.status === "error") {
        result.current.retry();
      }
    });
    expect(result.current.status).toBe("loading");
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "up" });
    });
  });

  it("aborts and reloads when the deps change, then aborts on unmount", async () => {
    const signals: AbortSignal[] = [];
    const { result, rerender, unmount } = renderHook(
      ({ id }: { id: string }) =>
        useLoad(
          (signal) => {
            signals.push(signal);
            return id === "a" ? Promise.resolve(id) : new Promise<string>(() => undefined);
          },
          [id],
        ),
      { initialProps: { id: "a" } },
    );
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "a" });
    });
    rerender({ id: "b" });
    expect(result.current).toMatchObject({ status: "ready", data: "a", reloading: true });
    expect(signals).toHaveLength(2);
    expect(signals[0]?.aborted).toBe(true);
    unmount();
    expect(signals[1]?.aborted).toBe(true);
  });
});
