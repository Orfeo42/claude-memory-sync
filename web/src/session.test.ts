import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const fetchMock = vi.fn<typeof fetch>();
const reload = vi.fn();
const HASH = "#/settings/general";

const serve = (probe: () => Promise<Response>): void => {
  fetchMock.mockImplementation((url) =>
    url === "/oauth2/auth" ? probe() : Promise.resolve(new Response("Unauthorized", { status: 401 })),
  );
};

const answers = (status: number) => (): Promise<Response> => Promise.resolve(new Response(null, { status }));

const probes = (): number => fetchMock.mock.calls.filter(([url]) => url === "/oauth2/auth").length;

const settled = async (promise: Promise<unknown>): Promise<boolean> => {
  let done = false;
  const mark = (): void => {
    done = true;
  };
  void promise.then(mark, mark);
  await new Promise((resolve) => setTimeout(resolve, 20));
  return done;
};

const load = async () => ({
  api: await import("./api"),
  session: await import("./session"),
});

const storedKeys = (): string[] => Object.keys(window.sessionStorage).sort();

describe("session end", () => {
  beforeEach(() => {
    vi.resetModules();
    fetchMock.mockReset();
    reload.mockReset();
    window.sessionStorage.clear();
    window.location.hash = "";
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("location", { pathname: "/", search: "?a=1", hash: HASH, reload });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("saves the drafts, reloads once for two failures and keeps them pending", async () => {
    serve(answers(401));
    const { api, session } = await load();
    session.registerDraft("one", { text: "typed" });
    session.registerDraft("two", undefined);
    const both = [api.listFlows(), api.getOverview()];
    for (const call of both) {
      expect(await settled(call)).toBe(false);
    }
    expect(probes()).toBe(1);
    expect(fetchMock).toHaveBeenCalledWith("/oauth2/auth", { cache: "no-store" });
    expect(reload).toHaveBeenCalledOnce();
    expect(session.isLeavingSaved()).toBe(true);
    expect(storedKeys()).toEqual(["session:draft:/?a=1 one", "session:reloaded"]);
    expect(session.takeDraft("one")).toEqual({ text: "typed" });
    expect(session.takeDraft("one")).toBeUndefined();
  });

  it("forgets a draft that was unregistered", async () => {
    serve(answers(401));
    const { session } = await load();
    session.registerDraft("one", "typed")();
    void session.checkSession();
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalled();
    });
    expect(session.hasDraft("one")).toBe(false);
  });

  it.each([
    ["202", answers(202)],
    ["404", answers(404)],
    ["a network error", () => Promise.reject(new TypeError("failed"))],
  ])("keeps the normal error when the probe answers %s", async (_, probe) => {
    serve(probe);
    const { api, session } = await load();
    session.registerDraft("one", "typed");
    await expect(api.listFlows()).rejects.toMatchObject({ message: "Request failed (401)", status: 401 });
    await expect(api.listFlows()).rejects.toMatchObject({ status: 401 });
    expect(probes()).toBe(2);
    expect(reload).not.toHaveBeenCalled();
    expect(storedKeys()).toEqual([]);
  });

  it("does not reload again within ten seconds", async () => {
    serve(answers(401));
    window.sessionStorage.setItem("session:reloaded", String(Date.now() - 9_000));
    const { api } = await load();
    await expect(api.listFlows()).rejects.toMatchObject({
      message: "Your session has ended. Log in again in a new tab, then retry here: reloading loses unsaved changes.",
      status: 401,
    });
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads again after ten seconds", async () => {
    serve(answers(401));
    window.sessionStorage.setItem("session:reloaded", String(Date.now() - 11_000));
    const { session } = await load();
    void session.checkSession();
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalledOnce();
    });
  });

  it("reloads and reports the failure when the drafts cannot be stored", async () => {
    serve(answers(401));
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("full", "QuotaExceededError");
    });
    const { api, session } = await load();
    session.registerDraft("one", "typed");
    await expect(api.listFlows()).rejects.toMatchObject({ status: 401 });
    expect(reload).toHaveBeenCalledOnce();
    expect(session.isLeavingSaved()).toBe(false);
  });

  it("drops a stored draft that is not JSON", async () => {
    window.sessionStorage.setItem("session:draft:/?a=1 one", "{");
    const { session } = await load();
    expect(session.takeDraft("one")).toBeUndefined();
    expect(storedKeys()).toEqual([]);
  });

  it("brings back the view the login dropped, once", async () => {
    vi.unstubAllGlobals();
    window.sessionStorage.setItem("session:view:/", HASH);
    const { session } = await load();
    session.restoreView();
    expect(window.location.hash).toBe(HASH);
    expect(storedKeys()).toEqual([]);
  });

  it("keeps a view that is already in the address", async () => {
    vi.unstubAllGlobals();
    window.location.hash = "#/overview";
    window.sessionStorage.setItem("session:view:/", HASH);
    const { session } = await load();
    session.restoreView();
    expect(window.location.hash).toBe("#/overview");
    expect(storedKeys()).toEqual([]);
  });

  it.each(["setItem", "getItem"] as const)("asks for one reload within the gap when %s fails", async (method) => {
    serve(answers(401));
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("full", "QuotaExceededError");
    });
    vi.spyOn(Storage.prototype, method).mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    const { session } = await load();
    session.registerDraft("one", "typed");
    await expect(session.checkSession()).resolves.toBe("blocked");
    await expect(session.checkSession()).resolves.toBe("blocked");
    expect(reload).toHaveBeenCalledOnce();
  });

  it("waits for the tab to be shown before it asks the proxy and leaves", async () => {
    serve(answers(401));
    const visibility = vi.spyOn(Document.prototype, "visibilityState", "get").mockReturnValue("hidden");
    const { api } = await load();
    const call = api.listFlows();
    expect(await settled(call)).toBe(false);
    document.dispatchEvent(new Event("visibilitychange"));
    expect(await settled(call)).toBe(false);
    expect(probes()).toBe(0);
    expect(reload).not.toHaveBeenCalled();
    visibility.mockReturnValue("visible");
    document.dispatchEvent(new Event("visibilitychange"));
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalledOnce();
    });
    expect(probes()).toBe(1);
  });

  it("keeps the normal error when the login happened elsewhere while the tab was hidden", async () => {
    const visibility = vi.spyOn(Document.prototype, "visibilityState", "get").mockReturnValue("hidden");
    serve(answers(202));
    const { api } = await load();
    const call = api.listFlows();
    expect(await settled(call)).toBe(false);
    visibility.mockReturnValue("visible");
    document.dispatchEvent(new Event("visibilitychange"));
    await expect(call).rejects.toMatchObject({ message: "Request failed (401)", status: 401 });
    expect(reload).not.toHaveBeenCalled();
  });

  it("returns an unanswered message to the input, before the draft", async () => {
    const { session } = await load();
    const answered = [
      { id: 1, role: "user" as const, content: "why" },
      { id: 2, role: "assistant" as const, content: "because" },
    ];
    const asked = [...answered, { id: 3, role: "user" as const, content: "and then" }];
    expect(session.returnUnanswered(asked, "typed")).toEqual({ messages: answered, draft: "and then\ntyped" });
    expect(session.returnUnanswered(asked, "")).toEqual({ messages: answered, draft: "and then" });
    expect(session.returnUnanswered(answered, "typed")).toEqual({ messages: answered, draft: "typed" });
    expect(session.returnUnanswered([], "")).toEqual({ messages: [], draft: "" });
  });

  it("keeps the view up to date without any API call", async () => {
    vi.unstubAllGlobals();
    const listen = vi.spyOn(window, "addEventListener");
    window.location.hash = HASH;
    const { session } = await load();
    session.trackView();
    expect(window.sessionStorage.getItem("session:view:/")).toBe(HASH);
    window.location.hash = "#/overview";
    await vi.waitFor(() => {
      expect(window.sessionStorage.getItem("session:view:/")).toBe("#/overview");
    });
    window.history.replaceState(null, "", "/");
    session.rememberView();
    expect(storedKeys()).toEqual([]);
    window.removeEventListener("hashchange", session.rememberView);
    expect(listen).toHaveBeenCalledWith("hashchange", session.rememberView);
  });
});
