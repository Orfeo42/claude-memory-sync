import { notifications } from "@mantine/notifications";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeRepeatDetail, makeRepeatList, makeRepeatPlace } from "../testData";
import { testRender } from "../ui/testRender";
import { ActivityPage } from "./ActivityPage";
import { RepeatDetail } from "./RepeatDetail";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  dismissRepeat: vi.fn(),
  getRepeat: vi.fn(),
  listRepeats: vi.fn(),
  restoreRepeat: vi.fn(),
}));

const onChanged = vi.fn();

const renderDetail = (): HTMLElement =>
  testRender(<RepeatDetail id="r1" onChanged={onChanged} />).container;

describe("RepeatDetail", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    vi.spyOn(notifications, "show").mockImplementation(() => "");
    vi.mocked(api.getRepeat).mockResolvedValue(makeRepeatDetail());
    vi.mocked(api.listRepeats).mockResolvedValue(makeRepeatList());
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.location.hash = "";
  });

  it("shows the facts and the places", async () => {
    vi.mocked(api.getRepeat).mockResolvedValue(
      makeRepeatDetail({
        places: [
          makeRepeatPlace(),
          makeRepeatPlace({ session_id: "x2", log: "agent-1", entry: 0, command: "" }),
        ],
      }),
    );
    renderDetail();
    expect(await screen.findByRole("heading", { name: "Error" })).toBeInTheDocument();
    expect(screen.getByText("Counted as")).toBeInTheDocument();
    expect(screen.getByText("make: *** [<path>] Error <n>")).toBeInTheDocument();
    expect(screen.getByText("Projects: alpha-project, beta-project")).toBeInTheDocument();
    expect(screen.getByText("Machines: alpha-pc")).toBeInTheDocument();
    expect(screen.getByText("alpha-project · alpha-pc")).toBeInTheDocument();
    expect(screen.getByText("alpha-project · alpha-pc · Subagent: agent-1")).toBeInTheDocument();
    expect(screen.getAllByText("Command")).toHaveLength(1);
    expect(screen.getByText("make build")).toBeInTheDocument();
    const links = screen.getAllByRole("link", { name: "Open in session" });
    expect(links.map((link) => link.getAttribute("href"))).toEqual([
      "#/activity/sessions/x1/main/100",
      "#/activity/sessions/x2/agent-1/0",
    ]);
    expect(screen.getByText("Back").closest("a")).toHaveAttribute("href", "#/activity/repeated");
  });

  it("names the command of a sequence and shows text as text", async () => {
    vi.mocked(api.getRepeat).mockResolvedValue(
      makeRepeatDetail({
        kind: "sequence",
        example: '<img src="https://example.invalid/a.png">',
        places: [makeRepeatPlace({ text: "**bold**", command: "<script>x()</script>" })],
      }),
    );
    const container = renderDetail();
    expect(await screen.findByText("First command")).toBeInTheDocument();
    expect(screen.getByText('<img src="https://example.invalid/a.png">')).toBeInTheDocument();
    expect(screen.getByText("**bold**")).toBeInTheDocument();
    expect(container.querySelector("img, script, strong")).toBeNull();
  });

  it("dismisses, returns to the list and reloads it", async () => {
    const user = userEvent.setup();
    vi.mocked(api.dismissRepeat).mockResolvedValue();
    window.location.hash = "#/activity/repeated/r1";
    testRender(<ActivityPage view="repeated" id="r1" />);
    await user.click(await screen.findByRole("button", { name: "Dismiss" }));
    expect(api.dismissRepeat).toHaveBeenCalledWith("r1");
    expect(notifications.show).toHaveBeenCalledWith({ color: "green", message: "Dismissed" });
    expect(window.location.hash).toBe("#/activity/repeated");
    expect(api.listRepeats).toHaveBeenCalledTimes(2);
  });

  it("restores a dismissed candidate", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getRepeat).mockResolvedValue(makeRepeatDetail({ dismissed: true }));
    vi.mocked(api.restoreRepeat).mockResolvedValue();
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Restore" }));
    expect(api.restoreRepeat).toHaveBeenCalledWith("r1");
    expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
    expect(notifications.show).toHaveBeenCalledWith({ color: "green", message: "Restored" });
    expect(onChanged).toHaveBeenCalled();
  });

  it("shows why the dismiss failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.dismissRepeat).mockRejectedValue(new Error("store busy"));
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Dismiss" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("store busy");
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("shows the load error", async () => {
    vi.mocked(api.getRepeat).mockRejectedValue(new api.ApiError("not found", 404));
    renderDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("not found");
  });
});
