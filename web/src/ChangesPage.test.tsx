import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { ChangesPage } from "./ChangesPage";
import { makeChange } from "./testData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getChange: vi.fn(),
  listChanges: vi.fn(),
  undoChange: vi.fn(),
}));

describe("ChangesPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listChanges).mockResolvedValue([makeChange()]);
  });

  it("lists changes with a link to the run", async () => {
    render(<ChangesPage />);
    expect(await screen.findByText("Merged two deploy notes")).toBeInTheDocument();
    expect(screen.getByText("merged")).toBeInTheDocument();
    expect(screen.getByText("near-duplicate entries")).toBeInTheDocument();
    expect(
      screen.getByText("projects/alpha/memory/deploy.md"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "run" })).toHaveAttribute(
      "href",
      "#/runs/run-1",
    );
    expect(api.listChanges).toHaveBeenCalledWith(
      { limit: 100 },
      expect.any(AbortSignal),
    );
  });

  it("renders a rewritten change", async () => {
    vi.mocked(api.listChanges).mockResolvedValue([
      makeChange({ kind: "rewritten", summary: "Rewrote the deploy note" }),
    ]);
    render(<ChangesPage />);
    expect(await screen.findByText("Rewrote the deploy note")).toBeInTheDocument();
    expect(screen.getByText("rewritten")).toHaveClass("kind-rewritten");
  });

  it("renders a topics change", async () => {
    vi.mocked(api.listChanges).mockResolvedValue([
      makeChange({ kind: "topics", summary: "Grouped the deploy notes" }),
    ]);
    render(<ChangesPage />);
    expect(await screen.findByText("Grouped the deploy notes")).toBeInTheDocument();
    expect(screen.getByText("topics")).toHaveClass("kind-topics");
  });

  it("renders a facts change", async () => {
    vi.mocked(api.listChanges).mockResolvedValue([
      makeChange({ kind: "facts", summary: "Recorded the deploy facts" }),
    ]);
    render(<ChangesPage />);
    expect(await screen.findByText("Recorded the deploy facts")).toBeInTheDocument();
    expect(screen.getByText("facts")).toHaveClass("kind-facts");
  });

  it("sends the filter to the server", async () => {
    const user = userEvent.setup();
    render(<ChangesPage />);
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
    render(<ChangesPage />);
    expect(await screen.findByText("No changes found.")).toBeInTheDocument();
  });

  it("shows a load error", async () => {
    vi.mocked(api.listChanges).mockRejectedValue(new Error("down"));
    render(<ChangesPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("undoes a change in two steps", async () => {
    const user = userEvent.setup();
    vi.mocked(api.undoChange).mockResolvedValue(
      makeChange({ undone_at: "2026-11-03T09:00:00Z", undo_sha: "abc" }),
    );
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    expect(api.undoChange).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Confirm undo" }));
    expect(api.undoChange).toHaveBeenCalledWith("c1");
    expect(await screen.findByText(/^undone /)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("cancels the confirmation", async () => {
    const user = userEvent.setup();
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: "Undo" })).toBeInTheDocument();
    expect(api.undoChange).not.toHaveBeenCalled();
  });

  it("disables the buttons while the request runs", async () => {
    const user = userEvent.setup();
    let resolve: (change: ReturnType<typeof makeChange>) => void = () => {};
    vi.mocked(api.undoChange).mockReturnValue(
      new Promise((done) => {
        resolve = done;
      }),
    );
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await user.click(screen.getByRole("button", { name: "Confirm undo" }));
    expect(screen.getByRole("button", { name: "Confirm undo" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
    resolve(makeChange({ undone_at: "2026-11-03T09:00:00Z" }));
    expect(await screen.findByText(/^undone /)).toBeInTheDocument();
  });

  it("shows the conflict message inline", async () => {
    const user = userEvent.setup();
    vi.mocked(api.undoChange).mockRejectedValue(
      new api.ApiError("revert conflicts with later edits", 409),
    );
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await user.click(screen.getByRole("button", { name: "Confirm undo" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "revert conflicts with later edits",
    );
    expect(screen.getByRole("button", { name: "Confirm undo" })).toBeEnabled();
  });

  it("loads the diff once on first open", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getChange).mockResolvedValue({
      ...makeChange(),
      diff: "-old\n+new",
    });
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Show diff" }));
    expect(await screen.findByText(/\+new/)).toBeInTheDocument();
    expect(api.getChange).toHaveBeenCalledWith("c1");
    await user.click(screen.getByRole("button", { name: "Show diff" }));
    expect(screen.queryByText(/\+new/)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Show diff" }));
    expect(await screen.findByText(/\+new/)).toBeInTheDocument();
    expect(api.getChange).toHaveBeenCalledTimes(1);
  });

  it("says when there is no diff", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getChange).mockResolvedValue({ ...makeChange(), diff: "" });
    render(<ChangesPage />);
    await user.click(await screen.findByRole("button", { name: "Show diff" }));
    expect(await screen.findByText("No diff available")).toBeInTheDocument();
  });
});
