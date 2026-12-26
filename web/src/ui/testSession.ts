import { expect, vi } from "vitest";
import { checkSession } from "../session";

export const endSession = async (): Promise<void> => {
  const reload = vi.fn();
  const { pathname, search, hash } = window.location;
  vi.stubGlobal("fetch", vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 401 })));
  vi.stubGlobal("location", { pathname, search, hash, reload });
  void checkSession();
  await vi.waitFor(() => {
    expect(reload).toHaveBeenCalledOnce();
  });
  vi.unstubAllGlobals();
};
