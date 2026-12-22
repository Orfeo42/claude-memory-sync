import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeChange } from "../testData";
import { testRender } from "../ui/testRender";
import { ChangeList } from "./ChangeList";
import type { ChangeFilter } from "./ChangeList";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getChange: vi.fn(),
  listChanges: vi.fn(),
  undoChange: vi.fn(),
}));

const Harness = (): JSX.Element => {
  const [filter, setFilter] = useState<ChangeFilter>("all");
  return <ChangeList filter={filter} onFilter={setFilter} />;
};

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
    expect(api.listChanges).toHaveBeenCalledWith({ limit: 100 }, expect.any(AbortSignal));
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
      { limit: 100, undone: false },
      expect.any(AbortSignal),
    );
    await user.selectOptions(screen.getByLabelText("Show"), "undone");
    expect(api.listChanges).toHaveBeenLastCalledWith(
      { limit: 100, undone: true },
      expect.any(AbortSignal),
    );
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
