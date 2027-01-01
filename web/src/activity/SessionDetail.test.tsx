import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeExtractDetail, makeExtractEntry, makeExtractLog } from "../testData";
import { testRender } from "../ui/testRender";
import { SessionDetail } from "./SessionDetail";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  deleteExtract: vi.fn(),
  getExtract: vi.fn(),
  listExtractEntries: vi.fn(),
}));

const LONG_OUTPUT = Array.from({ length: 20 }, (_, index) => `line ${String(index)}`).join("\n");

const onDeleted = vi.fn();

const renderDetail = (): HTMLElement =>
  testRender(<SessionDetail id="x1" onDeleted={onDeleted} />).container;

describe("SessionDetail", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getExtract).mockResolvedValue(makeExtractDetail());
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [makeExtractEntry()],
      total: 1,
    });
  });

  it("shows the session facts", async () => {
    renderDetail();
    expect(await screen.findByRole("heading", { name: "Fix the build" })).toBeInTheDocument();
    expect(screen.getByText("alpha-project · alpha-pc")).toBeInTheDocument();
    expect(screen.getByText("session-1").tagName).toBe("CODE");
    expect(screen.getByText("4 entries · 2.0 KiB")).toBeInTheDocument();
    expect(screen.queryByLabelText("Log")).toBeNull();
    expect(screen.queryByText(/left out/)).toBeNull();
    expect(screen.getByText("Back").closest("a")).toHaveAttribute("href", "#/activity/sessions");
  });

  it("names the tool of the session", async () => {
    renderDetail();
    expect(await screen.findByText("claude")).toBeInTheDocument();
  });

  it("shows no tool when the session has none", async () => {
    vi.mocked(api.getExtract).mockResolvedValue(makeExtractDetail({ tool: "" }));
    renderDetail();
    expect(await screen.findByRole("heading", { name: "Fix the build" })).toBeInTheDocument();
    expect(screen.queryByText("claude")).toBeNull();
  });

  it("says which entry failed", async () => {
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [
        makeExtractEntry({ kind: "tool_output", tool: "shell", text: "ok" }),
        makeExtractEntry({ kind: "tool_output", tool: "shell", text: "boom", failed: true }),
      ],
      total: 2,
    });
    renderDetail();
    expect(await screen.findByText("failed")).toBeInTheDocument();
    const [passed, failed] = screen.getAllByRole("listitem");
    expect(passed).not.toHaveTextContent("failed");
    expect(failed).toHaveTextContent("Tool output: shell");
    expect(failed).toHaveTextContent("failed");
  });

  it("switches between the main session and a subagent", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getExtract).mockResolvedValue(
      makeExtractDetail({
        logs: [
          makeExtractLog(),
          makeExtractLog({ log: "agent-1", title: "Search the code", dropped: 2 }),
          makeExtractLog({ log: "agent-2" }),
        ],
      }),
    );
    renderDetail();
    const select = await screen.findByLabelText("Log");
    expect(screen.getByRole("option", { name: "Main session" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Subagent: agent-2" })).toBeInTheDocument();
    await user.selectOptions(select, "Subagent: Search the code");
    expect(api.listExtractEntries).toHaveBeenLastCalledWith(
      "x1",
      { log: "agent-1", offset: 0, limit: 100 },
      expect.any(AbortSignal),
    );
    expect(
      screen.getByText("2 entries were left out because they held or could hold a secret."),
    ).toBeInTheDocument();
  });

  it("says that one entry was left out", async () => {
    vi.mocked(api.getExtract).mockResolvedValue(
      makeExtractDetail({ logs: [makeExtractLog({ dropped: 1 })] }),
    );
    renderDetail();
    expect(
      await screen.findByText("1 entry was left out because it held or could hold a secret."),
    ).toBeInTheDocument();
  });

  it("labels and marks the four kinds of entry", async () => {
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [
        makeExtractEntry(),
        makeExtractEntry({ kind: "assistant", text: "**Done**" }),
        makeExtractEntry({ kind: "tool_call", tool: "Bash", text: "make build" }),
        makeExtractEntry({ kind: "tool_output", tool: "Bash", text: "ok" }),
      ],
      total: 4,
    });
    renderDetail();
    expect(await screen.findByText("Tool call: Bash")).toBeInTheDocument();
    const kinds = screen.getAllByRole("listitem").map((item) => item.dataset.kind);
    expect(kinds).toEqual(["user", "assistant", "tool_call", "tool_output"]);
    expect(screen.getByText("User")).toBeInTheDocument();
    expect(screen.getByText("Assistant")).toBeInTheDocument();
    expect(screen.getByText("Tool output: Bash")).toBeInTheDocument();
    expect(screen.getByText("Done").tagName).toBe("STRONG");
    expect(screen.queryByRole("button", { name: "Show all" })).toBeNull();
  });

  it("folds a very long message and leaves a normal one open", async () => {
    const user = userEvent.setup();
    const normal = `${"n".repeat(3990)} normal end`.slice(-4000);
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [
        makeExtractEntry({ text: normal }),
        makeExtractEntry({ kind: "assistant", text: `${"a".repeat(4000)} long end` }),
      ],
      total: 2,
    });
    renderDetail();
    const button = await screen.findByRole("button", { name: "Show all" });
    expect(screen.getByText(/normal end/)).toBeInTheDocument();
    expect(screen.queryByText(/long end/)).toBeNull();
    await user.click(button);
    expect(screen.getByText(/long end/)).toBeInTheDocument();
  });

  it("collapses a long tool output until asked", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [makeExtractEntry({ kind: "tool_output", text: LONG_OUTPUT })],
      total: 1,
    });
    renderDetail();
    const button = await screen.findByRole("button", { name: "Show all" });
    const output = screen.getByText(/line 19/);
    expect(output).toHaveAttribute("data-collapsed");
    await user.click(button);
    expect(output).not.toHaveAttribute("data-collapsed");
    expect(screen.getByRole("button", { name: "Show less" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  it("appends the next page of entries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listExtractEntries).mockImplementation((_, query) =>
      Promise.resolve({
        entries: [makeExtractEntry({ text: query.offset === 0 ? "first" : "second" })],
        total: 2,
      }),
    );
    renderDetail();
    expect(await screen.findByText("1 of 2 entries")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByText("2 of 2 entries")).toBeInTheDocument();
    expect(screen.getByText("first")).toBeInTheDocument();
    expect(screen.getByText("second")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("shows HTML in a message as text", async () => {
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [makeExtractEntry({ text: '<img src="https://example.invalid/a.png">' })],
      total: 1,
    });
    const container = renderDetail();
    expect(
      await screen.findByText('<img src="https://example.invalid/a.png">'),
    ).toBeInTheDocument();
    expect(container.querySelector("img")).toBeNull();
  });

  it("shows HTML in a tool output as text", async () => {
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [makeExtractEntry({ kind: "tool_output", text: "<script>x()</script>" })],
      total: 1,
    });
    const container = renderDetail();
    expect(await screen.findByText("<script>x()</script>")).toBeInTheDocument();
    expect(container.querySelector("script")).toBeNull();
  });

  it("does not load an image named in a message", async () => {
    vi.mocked(api.listExtractEntries).mockResolvedValue({
      entries: [makeExtractEntry({ text: "![chart](https://example.invalid/a.png)" })],
      total: 1,
    });
    const container = renderDetail();
    expect(await screen.findByText("[image: chart]")).toBeInTheDocument();
    expect(container.querySelector("img")).toBeNull();
  });

  it("deletes the session after a confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteExtract).mockResolvedValue();
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Delete session" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("does not come back when it is resumed");
    expect(dialog).toHaveTextContent("Its corrections under Habits are deleted too.");
    expect(api.deleteExtract).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole("button", { name: "Delete session" }));
    expect(onDeleted).toHaveBeenCalled();
  });

  it("shows why the session delete failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteExtract).mockRejectedValue(new Error("store busy"));
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Delete session" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Delete session" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("store busy");
    expect(onDeleted).not.toHaveBeenCalled();
  });

  it("shows the load error of the session", async () => {
    vi.mocked(api.getExtract).mockRejectedValue(new api.ApiError("session not found", 404));
    renderDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("session not found");
  });

  it("shows the load error of the entries", async () => {
    vi.mocked(api.listExtractEntries).mockRejectedValue(new Error("down"));
    renderDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });
});

describe("SessionDetail at a place", () => {
  const scrollIntoView = vi.fn();

  const renderAt = (log: string, entry: number): ReturnType<typeof testRender> =>
    testRender(<SessionDetail id="x1" place={{ log, entry }} onDeleted={onDeleted} />);

  beforeEach(() => {
    vi.resetAllMocks();
    window.HTMLElement.prototype.scrollIntoView = scrollIntoView;
    window.location.hash = "#/activity/sessions/x1/agent-1/100";
    vi.mocked(api.getExtract).mockResolvedValue(
      makeExtractDetail({ logs: [makeExtractLog(), makeExtractLog({ log: "agent-1" })] }),
    );
    vi.mocked(api.listExtractEntries).mockImplementation((_, query) =>
      Promise.resolve({
        entries: Array.from({ length: query.limit }, (__, index) =>
          makeExtractEntry({ text: `entry ${String(query.offset + index)}` }),
        ),
        total: 7636,
      }),
    );
  });

  afterEach(() => {
    window.location.hash = "";
  });

  it("loads the log from before the entry and marks it", async () => {
    renderAt("agent-1", 100);
    expect(await screen.findByText("entries 96 to 195 of 7636")).toBeInTheDocument();
    expect(screen.getByLabelText("Log")).toHaveValue("agent-1");
    expect(api.listExtractEntries).toHaveBeenCalledWith(
      "x1",
      { log: "agent-1", offset: 95, limit: 100 },
      expect.any(AbortSignal),
    );
    const marked = screen.getAllByRole("listitem").filter((item) => item.ariaCurrent === "true");
    expect(marked).toHaveLength(1);
    expect(marked[0]).toHaveTextContent("entry 100");
    expect(scrollIntoView).toHaveBeenCalledTimes(1);
  });

  it("continues after the loaded entries", async () => {
    const user = userEvent.setup();
    renderAt("agent-1", 100);
    await user.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByText("entries 96 to 295 of 7636")).toBeInTheDocument();
    expect(api.listExtractEntries).toHaveBeenLastCalledWith(
      "x1",
      { log: "agent-1", offset: 195, limit: 100 },
      expect.any(AbortSignal),
    );
  });

  it("takes a new place in the same session", async () => {
    const view = renderAt("agent-1", 100);
    await screen.findByText("entries 96 to 195 of 7636");
    view.rerender(<SessionDetail id="x1" place={{ log: "main", entry: 2 }} onDeleted={onDeleted} />);
    expect(await screen.findByText("100 of 7636 entries")).toBeInTheDocument();
    expect(screen.getByLabelText("Log")).toHaveValue("main");
    expect(screen.getByText("entry 2").closest("li")).toHaveAttribute("aria-current", "true");
  });

  it("shows the log from the beginning", async () => {
    const user = userEvent.setup();
    const view = renderAt("agent-1", 100);
    await user.click(await screen.findByRole("button", { name: "Show from the beginning" }));
    expect(window.location.hash).toBe("#/activity/sessions/x1");
    view.rerender(<SessionDetail id="x1" onDeleted={onDeleted} />);
    expect(await screen.findByText("100 of 7636 entries")).toBeInTheDocument();
    expect(screen.getByLabelText("Log")).toHaveValue("agent-1");
    expect(screen.getAllByRole("listitem").some((item) => item.ariaCurrent === "true")).toBe(false);
    expect(screen.queryByRole("button", { name: "Show from the beginning" })).toBeNull();
  });

  it("drops the place when another log is chosen", async () => {
    const user = userEvent.setup();
    const view = renderAt("agent-1", 100);
    await user.selectOptions(await screen.findByLabelText("Log"), "Main session");
    expect(window.location.hash).toBe("#/activity/sessions/x1");
    view.rerender(<SessionDetail id="x1" onDeleted={onDeleted} />);
    expect(screen.getByLabelText("Log")).toHaveValue("main");
    expect(await screen.findByText("100 of 7636 entries")).toBeInTheDocument();
  });
});
