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

  it("keeps the data and reports the error when a reload with the same deps fails", async () => {
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>();
    load.mockResolvedValueOnce("one").mockRejectedValueOnce(new Error("down"));
    const { result } = renderHook(() => useLoad(load, []));
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "one", reloadError: null });
    });
    act(() => {
      if (result.current.status === "ready") {
        result.current.reload();
      }
    });
    await waitFor(() => {
      expect(result.current).toMatchObject({
        status: "ready",
        data: "one",
        reloading: false,
        reloadError: "down",
      });
    });
  });

  it("reloads again after a failed reload and clears the error", async () => {
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>();
    load.mockResolvedValueOnce("one").mockRejectedValueOnce(new Error("down")).mockResolvedValueOnce("two");
    const { result } = renderHook(() => useLoad(load, []));
    const reload = (): void => {
      act(() => {
        if (result.current.status === "ready") {
          result.current.reload();
        }
      });
    };
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    reload();
    await waitFor(() => {
      expect(result.current).toMatchObject({ reloadError: "down" });
    });
    reload();
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "two", reloadError: null });
    });
  });

  it("does not show data of other deps when the load fails after they changed", async () => {
    const { result, rerender } = renderHook(
      ({ id }: { id: string }) =>
        useLoad(
          () => (id === "a" ? Promise.resolve(id) : Promise.reject(new Error("down"))),
          [id],
        ),
      { initialProps: { id: "a" } },
    );
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "ready", data: "a" });
    });
    rerender({ id: "b" });
    await waitFor(() => {
      expect(result.current).toMatchObject({ status: "error", message: "down" });
    });
    expect(result.current).not.toHaveProperty("data");
  });

  it("drops an old reload error while loading after the deps changed", async () => {
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>();
    load
      .mockResolvedValueOnce("one")
      .mockRejectedValueOnce(new Error("down"))
      .mockImplementation(() => new Promise<string>(() => undefined));
    const { result, rerender } = renderHook(({ id }: { id: string }) => useLoad(load, [id]), {
      initialProps: { id: "a" },
    });
    await waitFor(() => {
      expect(result.current.status).toBe("ready");
    });
    act(() => {
      if (result.current.status === "ready") {
        result.current.reload();
      }
    });
    await waitFor(() => {
      expect(result.current).toMatchObject({ reloadError: "down" });
    });
    rerender({ id: "b" });
    expect(result.current).toMatchObject({
      status: "ready",
      data: "one",
      reloading: true,
      reloadError: null,
    });
  });
});
