import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";

vi.mock("./overview/OverviewPage", () => {
  throw new Error("chunk is gone");
});

vi.mock("./knowledge/cost/CostPage", () => ({
  CostPage: () => {
    throw new Error("render failed");
  },
}));

vi.mock("./knowledge/insights/InsightsPage", () => ({
  InsightsPage: () => <p>insights page</p>,
}));

const FAILURE = "This page could not be loaded";

const go = (hash: string): void => {
  act(() => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
};

describe("App page errors", () => {
  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    window.location.hash = "";
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("shows a message and keeps the navbar when a page cannot be loaded", async () => {
    render(<App />);
    expect(await screen.findByText(FAILURE)).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Sections" })).toBeInTheDocument();
  });

  it("shows a message and keeps the navbar when a page throws while rendering", async () => {
    window.location.hash = "#/knowledge/cost";
    render(<App />);
    expect(await screen.findByText(FAILURE)).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Sections" })).toBeInTheDocument();
  });

  it("shows the next page after a route change", async () => {
    window.location.hash = "#/knowledge/cost";
    render(<App />);
    await screen.findByText(FAILURE);
    go("#/knowledge/insights");
    expect(await screen.findByText("insights page")).toBeInTheDocument();
    expect(screen.queryByText(FAILURE)).not.toBeInTheDocument();
  });

  it("reloads the browser page from the message", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/knowledge/cost";
    render(<App />);
    const button = await screen.findByRole("button", { name: "Reload" });
    const reload = vi.fn();
    vi.stubGlobal("location", { hash: window.location.hash, reload });
    await user.click(button);
    expect(reload).toHaveBeenCalledOnce();
  });
});
