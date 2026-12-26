import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeRepeatCandidate, makeRepeatDetail, makeRepeatList } from "../testData";
import { testRender } from "../ui/testRender";
import { ActivityPage } from "./ActivityPage";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getRepeat: vi.fn(),
  listRepeats: vi.fn(),
  listFlows: vi.fn(),
  listRuns: vi.fn(),
}));

const EMPTY = makeRepeatList({ candidates: [], total: 0 });

const renderList = (): void => {
  testRender(<ActivityPage view="repeated" id={null} />);
};

describe("ActivityPage repeated", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    window.location.hash = "#/activity/repeated";
    vi.mocked(api.listFlows).mockResolvedValue([]);
    vi.mocked(api.listRuns).mockResolvedValue([]);
    vi.mocked(api.listRepeats).mockResolvedValue(makeRepeatList());
    vi.mocked(api.getRepeat).mockResolvedValue(makeRepeatDetail());
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.location.hash = "";
  });

  it("lists candidates with their kind, figures and link", async () => {
    vi.mocked(api.listRepeats).mockResolvedValue(
      makeRepeatList({
        candidates: [
          makeRepeatCandidate(),
          makeRepeatCandidate({ id: "r2", kind: "sequence", example: "git fetch\ngit status" }),
        ],
        total: 2,
      }),
    );
    renderList();
    const link = await screen.findByRole("link", { name: /Error 2/ });
    expect(link).toHaveAttribute("href", "#/activity/repeated/r1");
    expect(link).toHaveTextContent("Error");
    expect(link).toHaveTextContent("20 sessions · 2 projects · 76 times · last seen");
    expect(screen.getByRole("link", { name: /git fetch/ })).toHaveTextContent("Commands");
    expect(api.listRepeats).toHaveBeenCalledWith(
      { limit: 50, offset: 0, dismissed: false },
      expect.any(AbortSignal),
    );
  });

  it("sends the filters to the server", async () => {
    const user = userEvent.setup();
    renderList();
    await screen.findByRole("link", { name: /Error 2/ });
    await user.selectOptions(screen.getByLabelText("Kind"), "Errors");
    await user.selectOptions(await screen.findByLabelText("Project"), "HOME-alpha-project");
    await user.selectOptions(screen.getByLabelText("Show"), "Dismissed");
    expect(api.listRepeats).toHaveBeenLastCalledWith(
      { limit: 50, offset: 0, dismissed: true, kind: "error", project: "HOME-alpha-project" },
      expect.any(AbortSignal),
    );
  });

  it("loads more by offset", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listRepeats).mockImplementation((query) =>
      Promise.resolve(
        makeRepeatList({
          candidates: [
            makeRepeatCandidate(query.offset === 0 ? {} : { id: "r2", example: "second error" }),
          ],
          total: 2,
        }),
      ),
    );
    renderList();
    await user.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: /second error/ })).toBeInTheDocument();
    expect(api.listRepeats).toHaveBeenLastCalledWith(
      { limit: 50, offset: 1, dismissed: false },
      expect.any(AbortSignal),
    );
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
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
    expect(api.listRepeats).toHaveBeenCalledTimes(2);
  });

  it("explains the empty list", async () => {
    vi.mocked(api.listRepeats).mockResolvedValue(EMPTY);
    renderList();
    expect(await screen.findByRole("heading", { name: "Nothing repeats yet" })).toBeInTheDocument();
    expect(
      screen.getByText(
        "An error or command sequence is listed once it appears in at least 3 sessions. 40 sessions were read.",
      ),
    ).toBeInTheDocument();
  });

  it("says when nothing matches or nothing is dismissed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listRepeats).mockResolvedValue(EMPTY);
    renderList();
    await screen.findByRole("heading", { name: "Nothing repeats yet" });
    await user.selectOptions(screen.getByLabelText("Show"), "Dismissed");
    expect(await screen.findByRole("heading", { name: "Nothing dismissed" })).toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText("Kind"), "Commands");
    expect(
      await screen.findByText("Nothing repeated matches these filters."),
    ).toBeInTheDocument();
  });

  it("shows the load error", async () => {
    vi.mocked(api.listRepeats).mockRejectedValue(new Error("down"));
    renderList();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("shows the selected candidate beside the list", async () => {
    testRender(<ActivityPage view="repeated" id="r1" />);
    expect(await screen.findByRole("heading", { name: "Places" })).toBeInTheDocument();
    const link = await screen.findByRole("link", { name: /76 times/ });
    expect(link).toHaveAttribute("aria-current", "true");
  });

  it("goes to the repeated route from the view control", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/activity";
    testRender(<ActivityPage view="runs" id={null} />);
    await user.click(within(screen.getByRole("radiogroup", { name: "View" })).getByText("Repeated"));
    expect(window.location.hash).toBe("#/activity/repeated");
  });
});
