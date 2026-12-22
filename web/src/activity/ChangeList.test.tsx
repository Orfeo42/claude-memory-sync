import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeChange, makeFlow } from "../testData";
import { testRender } from "../ui/testRender";
import { ChangeList } from "./ChangeList";
import type { ChangeFilters } from "./ChangeList";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getChange: vi.fn(),
  listChanges: vi.fn(),
  listFlows: vi.fn(),
  undoChange: vi.fn(),
}));

const Harness = (): JSX.Element => {
  const [filters, setFilters] = useState<ChangeFilters>({ flow: "", undone: "all", pages: 1 });
  return <ChangeList filters={filters} onFilters={setFilters} />;
};

const fullPage = Array.from({ length: 50 }, (_, index) =>
  makeChange({
    id: `c-${String(index)}`,
    summary: `Change ${String(index)}`,
    created_at: `2026-11-02T09:00:${String(59 - index).padStart(2, "0")}.5Z`,
  }),
);

const confirmUndo = async (): Promise<void> => {
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("button", { name: "Undo change" }));
};

describe("ChangeList", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listChanges).mockResolvedValue([makeChange()]);
    vi.mocked(api.listFlows).mockResolvedValue([makeFlow({ name: "dream" })]);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("shows a change with its files and run", async () => {
    testRender(<Harness />);
    expect(await screen.findByText("Merged two deploy notes")).toBeInTheDocument();
    expect(screen.getByText("merged")).toBeInTheDocument();
    expect(screen.getByText("near-duplicate entries")).toBeInTheDocument();
    expect(screen.getByText("0123456")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "projects/alpha/memory/deploy.md" }),
    ).toHaveAttribute(
      "href",
      "#/knowledge/files/projects%2Falpha%2Fmemory%2Fdeploy.md",
    );
    expect(screen.getByRole("link", { name: "View run" })).toHaveAttribute(
      "href",
      "#/activity/run-1",
    );
    expect(api.listChanges).toHaveBeenCalledWith({ limit: 50 }, expect.any(AbortSignal));
  });

  it("has no run link for a library edit", async () => {
    vi.mocked(api.listChanges).mockResolvedValue([
      makeChange({ flow: "library", kind: "rewritten" }),
    ]);
    testRender(<Harness />);
    expect(await screen.findByText("rewritten")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "View run" })).toBeNull();
  });

  it("sends the filter to the server", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await screen.findByText("Merged two deploy notes");
    await user.selectOptions(screen.getByLabelText("Show"), "active");
    expect(api.listChanges).toHaveBeenLastCalledWith(
      { limit: 50, undone: false },
      expect.any(AbortSignal),
    );
    await user.selectOptions(screen.getByLabelText("Show"), "undone");
    expect(api.listChanges).toHaveBeenLastCalledWith(
      { limit: 50, undone: true },
      expect.any(AbortSignal),
    );
  });

  it("filters by flow, library edits included", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await screen.findByRole("option", { name: "Dream" });
    await user.selectOptions(screen.getByLabelText("Flow"), "library");
    expect(api.listChanges).toHaveBeenLastCalledWith(
      { limit: 50, flow: "library" },
      expect.any(AbortSignal),
    );
  });

  it("loads older changes using before", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listChanges).mockImplementation((query) =>
      Promise.resolve(
        query.before === undefined ? fullPage : [makeChange({ id: "old", summary: "Oldest" })],
      ),
    );
    testRender(<Harness />);
    await user.click(await screen.findByRole("button", { name: "Load older" }));
    expect(api.listChanges).toHaveBeenLastCalledWith(
      { limit: 50, before: "2026-11-02T09:00:10.5Z" },
      expect.any(AbortSignal),
    );
    expect(screen.getAllByRole("article")).toHaveLength(51);
    expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  });

  it("refreshes every 30 seconds and keeps the list when it fails", async () => {
    vi.useFakeTimers();
    testRender(<Harness />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    vi.mocked(api.listChanges).mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(api.listChanges).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("alert")).toHaveTextContent("offline");
    expect(screen.getByText("Merged two deploy notes")).toBeInTheDocument();
  });

  it("shows a summary of an older build as it is", async () => {
    const summary = "topics: 0 created, 0 merged, 0 deleted; entries: 2 linked, 0 unlinked";
    vi.mocked(api.listChanges).mockResolvedValue([makeChange({ kind: "topics", summary })]);
    testRender(<Harness />);
    expect(await screen.findByText(summary)).toBeInTheDocument();
  });

  it("shows the empty state", async () => {
    vi.mocked(api.listChanges).mockResolvedValue([]);
    testRender(<Harness />);
    expect(
      await screen.findByRole("heading", { name: "No changes to show" }),
    ).toBeInTheDocument();
  });

  it("shows a load error", async () => {
    vi.mocked(api.listChanges).mockRejectedValue(new Error("down"));
    testRender(<Harness />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("undoes only after confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.undoChange).mockResolvedValue(
      makeChange({ undone_at: "2026-11-03T09:00:00Z", undo_sha: "abc" }),
    );
    testRender(<Harness />);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(api.undoChange).not.toHaveBeenCalled();
    await confirmUndo();
    expect(api.undoChange).toHaveBeenCalledWith("c1");
    expect(await screen.findByText("undone")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("disables undo while the request runs", async () => {
    vi.mocked(api.undoChange).mockReturnValue(new Promise(() => undefined));
    testRender(<Harness />);
    await confirmUndo();
    expect(screen.getByRole("button", { name: "Undo" })).toBeDisabled();
  });

  it("explains a conflict and allows another try", async () => {
    vi.mocked(api.undoChange).mockRejectedValue(
      new api.ApiError("revert conflicts with later edits", 409),
    );
    testRender(<Harness />);
    await confirmUndo();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("This change could not be undone");
    expect(alert).toHaveTextContent("revert conflicts with later edits");
    expect(screen.getByRole("button", { name: "Undo" })).toBeEnabled();
  });

  it("loads the diff once on first open", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getChange).mockResolvedValue({ ...makeChange(), diff: "-old\n+new" });
    testRender(<Harness />);
    await user.click(await screen.findByRole("button", { name: "Show diff" }));
    expect(await screen.findByRole("region", { name: "Diff" })).toHaveTextContent("+new");
    expect(api.getChange).toHaveBeenCalledWith("c1", expect.any(AbortSignal));
    await user.click(screen.getByRole("button", { name: "Hide diff" }));
    expect(screen.queryByRole("region", { name: "Diff" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Show diff" }));
    expect(screen.getByRole("region", { name: "Diff" })).toBeInTheDocument();
    expect(api.getChange).toHaveBeenCalledTimes(1);
  });

  it("says when there is no diff", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getChange).mockResolvedValue({ ...makeChange(), diff: "" });
    testRender(<Harness />);
    await user.click(await screen.findByRole("button", { name: "Show diff" }));
    expect(await screen.findByText("No diff available")).toBeInTheDocument();
  });
});
