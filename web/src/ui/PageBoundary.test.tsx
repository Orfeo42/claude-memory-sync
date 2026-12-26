import { screen } from "@testing-library/react";
import { lazy, Suspense } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { PageBoundary } from "./PageBoundary";
import { testRender } from "./testRender";

const HASH = "#/knowledge/cost";

const probe = vi.fn<typeof fetch>();
const reload = vi.fn();

const openFailingPage = (): void => {
  const Failing = lazy(() => Promise.reject(new TypeError("Failed to fetch dynamically imported module")));
  testRender(
    <PageBoundary resetKey={HASH}>
      <Suspense fallback={null}>
        <Failing />
      </Suspense>
    </PageBoundary>,
  );
};

describe("PageBoundary", () => {
  beforeEach(() => {
    probe.mockReset();
    reload.mockReset();
    window.sessionStorage.clear();
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    vi.stubGlobal("fetch", probe);
    vi.stubGlobal("location", { pathname: "/", search: "", hash: HASH, reload });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("keeps the alert for a stale chunk while the session is valid", async () => {
    probe.mockResolvedValue(new Response(null, { status: 202 }));
    openFailingPage();
    expect(await screen.findByRole("alert")).toHaveTextContent("This page could not be loaded");
    await vi.waitFor(() => {
      expect(probe).toHaveBeenCalledWith("/oauth2/auth", { cache: "no-store" });
    });
    expect(reload).not.toHaveBeenCalled();
  });

  it("goes to the login and keeps the asked view when the session ended", async () => {
    probe.mockResolvedValue(new Response(null, { status: 401 }));
    openFailingPage();
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalledOnce();
    });
    expect(window.sessionStorage.getItem("session:view:/")).toBe(HASH);
    window.sessionStorage.clear();
  });
});
