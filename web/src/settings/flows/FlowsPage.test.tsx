import { notifications } from "@mantine/notifications";
import { act, cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makeFlow, makePromptSummary, makeRun } from "../../testData";
import type { Flow } from "../../types";
import { testRender } from "../../ui/testRender";
import { endSession } from "../../ui/testSession";
import { FlowsPage } from "./FlowsPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  listFlows: vi.fn(),
  getOverview: vi.fn(),
  runFlow: vi.fn(),
  setSchedule: vi.fn(),
  resetSchedule: vi.fn(),
  listChatPrompts: vi.fn(),
  getFlowChart: vi.fn(),
}));

const intake = makeFlow({ schedule: "*/10 * * * *", default_schedule: "*/10 * * * *" });
const dream = makeFlow({
  name: "dream",
  schedule: "0 1 1 1 *",
  default_schedule: "0 1 * * *",
  last_run: null,
});

const load = (flows: Flow[]): void => {
  vi.mocked(api.listFlows).mockResolvedValue(flows);
};

const card = async (name: string): Promise<HTMLElement> => screen.findByRole("region", { name });

describe("FlowsPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(notifications, "show").mockReturnValue("id");
    load([intake, dream]);
    vi.mocked(api.listChatPrompts).mockResolvedValue([]);
    vi.mocked(api.getOverview).mockResolvedValue({
      generated_at: "2026-11-02T09:00:00Z",
      attention: {
        pending_proposals: 0,
        pending_habit_suggestions: 0,
        failed_runs: [],
        held_files: [],
        machines_without_token: [],
        broken_links: 0,
        total: 0,
      },
      flows: [{ name: "intake", running: false, last_run: null, next_run: "2030-01-01T00:00:00Z" }],
      machines: [],
      store: { files: 0, topics: 0, projects: 0, bytes: 0, always_loaded_bytes: 0 },
      latest_changes: [],
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("shows each flow with its schedule in words, next and last run", async () => {
    testRender(<FlowsPage flow={null} />);
    const first = await card("Intake");
    expect(within(first).getByText("Every 10 minutes")).toBeInTheDocument();
    expect(await within(first).findByText(/in \d+ years/)).toBeInTheDocument();
    expect(within(first).getByText("succeeded")).toBeInTheDocument();
    expect(within(first).getByRole("link", { name: "Open the last Intake run" })).toHaveAttribute(
      "href",
      "#/activity/run-1",
    );
    expect(
      within(first).queryByRole("button", { name: "Reset to default" }),
    ).not.toBeInTheDocument();
    const second = await card("Dream");
    expect(within(second).getByText("Once a year on 1 January at 01:00")).toBeInTheDocument();
    expect(within(second).getByText("Default: Every day at 01:00")).toBeInTheDocument();
    expect(within(second).getByText("never")).toBeInTheDocument();
    expect(within(second).getByText(/Next run:/)).toHaveTextContent("Next run: not known");
  });

  it("runs a flow and reloads", async () => {
    const user = userEvent.setup();
    vi.mocked(api.runFlow).mockResolvedValue();
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Run Intake now" }));
    expect(api.runFlow).toHaveBeenCalledWith("intake");
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Intake started" }),
    );
    expect(api.listFlows).toHaveBeenCalledTimes(2);
  });

  it("says a flow is already running on a conflict", async () => {
    const user = userEvent.setup();
    vi.mocked(api.runFlow).mockRejectedValue(new api.ApiError("conflict", 409));
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Run Intake now" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Intake is already running");
  });

  it("disables run while the flow runs", async () => {
    load([makeFlow({ running: true, last_run: makeRun({ status: "running" }) })]);
    testRender(<FlowsPage flow={null} />);
    expect(await screen.findByRole("button", { name: "Run Intake now" })).toBeDisabled();
  });

  it("saves a schedule picked from the common choices", async () => {
    const user = userEvent.setup();
    vi.mocked(api.setSchedule).mockResolvedValue(intake);
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Edit Intake schedule" }));
    await user.selectOptions(screen.getByLabelText("Common choices"), "0 1 * * *");
    expect(screen.getByLabelText(/Cron expression/)).toHaveValue("0 1 * * *");
    await user.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(api.setSchedule).toHaveBeenCalledWith("intake", "0 1 * * *");
    expect(screen.queryByLabelText(/Cron expression/)).not.toBeInTheDocument();
  });

  it("shows the server validation error and keeps the draft", async () => {
    const user = userEvent.setup();
    vi.mocked(api.setSchedule).mockRejectedValue(new api.ApiError("invalid cron", 422));
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Edit Intake schedule" }));
    const input = screen.getByLabelText(/Cron expression/);
    await user.clear(input);
    await user.type(input, "nope");
    await user.click(screen.getByRole("button", { name: "Save schedule" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("invalid cron");
    expect(input).toHaveValue("nope");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByLabelText(/Cron expression/)).not.toBeInTheDocument();
  });

  it("resets a changed schedule after a confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.resetSchedule).mockResolvedValue(dream);
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Reset to default" }));
    expect(api.resetSchedule).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Reset to default" }));
    expect(api.resetSchedule).toHaveBeenCalledWith("dream");
  });

  it("shows the empty state", async () => {
    load([]);
    testRender(<FlowsPage flow={null} />);
    expect(await screen.findByText("No flows")).toBeInTheDocument();
  });

  it("shows a load error", async () => {
    vi.mocked(api.listFlows).mockRejectedValue(new Error("down"));
    testRender(<FlowsPage flow={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("refreshes the flows every few seconds", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    testRender(<FlowsPage flow={null} />);
    await card("Intake");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(api.listFlows).toHaveBeenCalledTimes(2);
  });

  it("keeps an open draft, shows the alert and goes on polling when a poll fails", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTimeAsync });
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Edit Intake schedule" }));
    const input = screen.getByLabelText(/Cron expression/);
    await user.clear(input);
    await user.type(input, "5 4 * * *");
    vi.mocked(api.listFlows).mockRejectedValueOnce(new api.ApiError("server down", 500));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(screen.getByRole("alert")).toHaveTextContent("server down");
    expect(screen.getByLabelText(/Cron expression/)).toHaveValue("5 4 * * *");
    const polls = vi.mocked(api.listFlows).mock.calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(api.listFlows).toHaveBeenCalledTimes(polls + 1);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByLabelText(/Cron expression/)).toHaveValue("5 4 * * *");
  });

  it("lists the chat prompts the API sends, without filtering them", async () => {
    vi.mocked(api.listChatPrompts).mockResolvedValue([
      makePromptSummary({ name: "library-chat", description: "Chats.", overridden: true }),
      makePromptSummary({ name: "intake-judge", flow: "intake" }),
    ]);
    testRender(<FlowsPage flow={null} />);
    const section = await screen.findByRole("region", { name: "Chat prompts" });
    expect(await within(section).findByRole("link", { name: "Library chat" })).toHaveAttribute(
      "href",
      "#/settings/prompts/library-chat",
    );
    expect(within(section).getByText("Chats.")).toBeInTheDocument();
    expect(within(section).getByText("Changed")).toBeInTheDocument();
    expect(within(section).getByRole("link", { name: "Intake judge" })).toBeInTheDocument();
  });

  it("keeps the flows when the prompts fail", async () => {
    vi.mocked(api.listChatPrompts).mockRejectedValue(new Error("no prompts"));
    testRender(<FlowsPage flow={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("no prompts");
    expect(await card("Intake")).toBeInTheDocument();
  });

  it("links each flow to its page", async () => {
    testRender(<FlowsPage flow={null} />);
    const first = await card("Intake");
    expect(within(first).getByRole("link", { name: "Intake" })).toHaveAttribute(
      "href",
      "#/settings/flows/intake",
    );
    expect(within(first).getByRole("link", { name: "Open flow Intake" })).toHaveAttribute(
      "href",
      "#/settings/flows/intake",
    );
  });

  it("reopens the schedule editor with the draft after the session ended", async () => {
    const user = userEvent.setup();
    testRender(<FlowsPage flow={null} />);
    await user.click(await screen.findByRole("button", { name: "Edit Intake schedule" }));
    const input = screen.getByLabelText(/Cron expression/);
    await user.clear(input);
    await user.type(input, "5 4 * * *");
    await endSession();
    cleanup();

    testRender(<FlowsPage flow={null} />);
    expect(await screen.findByLabelText(/Cron expression/)).toHaveValue("5 4 * * *");
    expect(screen.getAllByLabelText(/Cron expression/)).toHaveLength(1);
    expect(api.setSchedule).not.toHaveBeenCalled();
    window.sessionStorage.clear();
  });
});
