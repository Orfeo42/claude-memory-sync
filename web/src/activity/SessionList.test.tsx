import { notifications } from "@mantine/notifications";
import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeExtractDetail, makeExtractList, makeExtractSession } from "../testData";
import { testRender } from "../ui/testRender";
import { ActivityPage } from "./ActivityPage";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  deleteExtract: vi.fn(),
  deleteExtractProject: vi.fn(),
  getExtract: vi.fn(),
  listExtractEntries: vi.fn(),
  listExtracts: vi.fn(),
  listFlows: vi.fn(),
  listRuns: vi.fn(),
}));

const DELETE_PROJECT = "Delete all sessions of this project";

const renderList = (): void => {
  testRender(<ActivityPage view="sessions" id={null} />);
};

describe("ActivityPage sessions", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    vi.spyOn(notifications, "show").mockImplementation(() => "");
    window.location.hash = "#/activity/sessions";
    vi.mocked(api.listFlows).mockResolvedValue([]);
    vi.mocked(api.listRuns).mockResolvedValue([]);
    vi.mocked(api.listExtracts).mockResolvedValue(makeExtractList());
    vi.mocked(api.getExtract).mockResolvedValue(makeExtractDetail());
    vi.mocked(api.listExtractEntries).mockResolvedValue({ entries: [], total: 0 });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.location.hash = "";
  });

  it("lists sessions with their facts and a link", async () => {
    vi.mocked(api.listExtracts).mockResolvedValue(
      makeExtractList({ sessions: [makeExtractSession({ subagents: 2 })] }),
    );
    renderList();
    const link = await screen.findByRole("link", { name: /Fix the build/ });
    expect(link).toHaveAttribute("href", "#/activity/sessions/x1");
    expect(link).toHaveTextContent("alpha-project · alpha-pc");
    expect(link).toHaveTextContent("4 entries · 2 subagents · 2.0 KiB");
    expect(api.listExtracts).toHaveBeenCalledWith(
      { limit: 50, offset: 0 },
      expect.any(AbortSignal),
    );
  });

  it("names the tool of a session", async () => {
    renderList();
    const link = await screen.findByRole("link", { name: /Fix the build/ });
    expect(within(link).getByText("claude")).toBeInTheDocument();
  });

  it("shows no tool when the session has none", async () => {
    vi.mocked(api.listExtracts).mockResolvedValue(
      makeExtractList({ sessions: [makeExtractSession({ tool: "" })] }),
    );
    renderList();
    const link = await screen.findByRole("link", { name: /Fix the build/ });
    expect(within(link).queryByText("claude")).toBeNull();
  });

  it("names a session without a title", async () => {
    vi.mocked(api.listExtracts).mockResolvedValue(
      makeExtractList({ sessions: [makeExtractSession({ title: "" })] }),
    );
    renderList();
    expect(await screen.findByRole("link", { name: /Untitled session/ })).toBeInTheDocument();
  });

  it("sends the filters to the server", async () => {
    const user = userEvent.setup();
    renderList();
    await screen.findByRole("link", { name: /Fix the build/ });
    await user.selectOptions(screen.getByLabelText("Project"), "HOME-alpha-project");
    await user.selectOptions(await screen.findByLabelText("Machine"), "alpha-pc");
    expect(api.listExtracts).toHaveBeenLastCalledWith(
      { limit: 50, offset: 0, project: "HOME-alpha-project", machine: "alpha-pc" },
      expect.any(AbortSignal),
    );
  });

  it("loads older sessions by offset", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listExtracts).mockImplementation((query) =>
      Promise.resolve(
        makeExtractList({
          sessions: [
            makeExtractSession(
              query.offset === 0 ? {} : { id: "x2", title: "Older work" },
            ),
          ],
          total: 2,
        }),
      ),
    );
    renderList();
    await user.click(await screen.findByRole("button", { name: "Load older" }));
    expect(await screen.findByRole("link", { name: /Older work/ })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Fix the build/ })).toBeInTheDocument();
    expect(api.listExtracts).toHaveBeenLastCalledWith(
      { limit: 50, offset: 1 },
      expect.any(AbortSignal),
    );
    expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  });

  it("refreshes every 30 seconds", async () => {
    vi.useFakeTimers();
    renderList();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(api.listExtracts).toHaveBeenCalledTimes(2);
  });

  it("explains the empty list", async () => {
    vi.mocked(api.listExtracts).mockResolvedValue(
      makeExtractList({ sessions: [], total: 0, projects: [], machines: [] }),
    );
    renderList();
    expect(await screen.findByRole("heading", { name: "No sessions yet" })).toBeInTheDocument();
    expect(screen.getByText(/listed under sessions in its agent config/)).toBeInTheDocument();
  });

  it("says when no session matches the filters", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listExtracts).mockImplementation((query) =>
      Promise.resolve(
        query.machine === undefined
          ? makeExtractList()
          : makeExtractList({ sessions: [], total: 0 }),
      ),
    );
    renderList();
    await screen.findByRole("link", { name: /Fix the build/ });
    await user.selectOptions(screen.getByLabelText("Machine"), "alpha-pc");
    expect(await screen.findByText("No session matches these filters.")).toBeInTheDocument();
  });

  it("shows the load error", async () => {
    vi.mocked(api.listExtracts).mockRejectedValue(new Error("down"));
    renderList();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("offers the project delete only with a project filter", async () => {
    renderList();
    await screen.findByRole("link", { name: /Fix the build/ });
    expect(screen.queryByRole("button", { name: DELETE_PROJECT })).toBeNull();
  });

  it("deletes the sessions of a project after a confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteExtractProject).mockResolvedValue(3);
    renderList();
    await screen.findByRole("link", { name: /Fix the build/ });
    await user.selectOptions(screen.getByLabelText("Project"), "HOME-alpha-project");
    await user.click(await screen.findByRole("button", { name: DELETE_PROJECT }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("alpha-project from every machine: 3 sessions, 4.0 KiB.");
    expect(dialog).toHaveTextContent("do not come back when they are resumed");
    expect(dialog).toHaveTextContent("Their corrections under Habits are deleted too.");
    expect(api.deleteExtractProject).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole("button", { name: "Delete sessions" }));
    expect(api.deleteExtractProject).toHaveBeenCalledWith("HOME-alpha-project");
    expect(screen.getByLabelText("Project")).toHaveValue("");
    expect(api.listExtracts).toHaveBeenLastCalledWith(
      { limit: 50, offset: 0 },
      expect.any(AbortSignal),
    );
    expect(notifications.show).toHaveBeenCalledWith({
      color: "green",
      message: "3 sessions of alpha-project deleted",
    });
  });

  it("shows why the project delete failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteExtractProject).mockRejectedValue(new Error("store busy"));
    renderList();
    await screen.findByRole("link", { name: /Fix the build/ });
    await user.selectOptions(screen.getByLabelText("Project"), "HOME-alpha-project");
    await user.click(await screen.findByRole("button", { name: DELETE_PROJECT }));
    await user.click(await screen.findByRole("button", { name: "Delete sessions" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("store busy");
    expect(notifications.show).not.toHaveBeenCalled();
  });

  it("shows the selected session beside the list", async () => {
    testRender(<ActivityPage view="sessions" id="x1" />);
    expect(await screen.findByRole("heading", { name: "Entries" })).toBeInTheDocument();
    const link = await screen.findByRole("link", { name: /Fix the build/ });
    expect(link).toHaveAttribute("aria-current", "true");
  });

  it("returns to the list and reloads it after a session delete", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteExtract).mockResolvedValue();
    window.location.hash = "#/activity/sessions/x1";
    testRender(<ActivityPage view="sessions" id="x1" />);
    await user.click(await screen.findByRole("button", { name: "Delete session" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Delete session" }));
    expect(api.deleteExtract).toHaveBeenCalledWith("x1");
    expect(window.location.hash).toBe("#/activity/sessions");
    expect(api.listExtracts).toHaveBeenCalledTimes(2);
  });

  it("goes to the sessions route from the view control", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/activity";
    testRender(<ActivityPage view="runs" id={null} />);
    await user.click(within(screen.getByRole("radiogroup", { name: "View" })).getByText("Sessions"));
    expect(window.location.hash).toBe("#/activity/sessions");
  });

  it("goes back to the runs route from the view control", async () => {
    const user = userEvent.setup();
    renderList();
    await user.click(within(screen.getByRole("radiogroup", { name: "View" })).getByText("Runs"));
    expect(window.location.hash).toBe("#/activity");
  });
});
