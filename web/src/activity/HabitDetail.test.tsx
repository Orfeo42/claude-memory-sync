import { notifications } from "@mantine/notifications";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeHabit, makeHabitCase, makeHabitList } from "../testData";
import type { HabitCase } from "../types";
import { testRender } from "../ui/testRender";
import { HabitDetail } from "./HabitDetail";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  decideHabitCase: vi.fn(),
  deleteHabitCase: vi.fn(),
  listHabitCases: vi.fn(),
  listHabits: vi.fn(),
  saveHabit: vi.fn(),
}));

const onChanged = vi.fn();

const renderDetail = (id = "h1"): HTMLElement =>
  testRender(<HabitDetail id={id} onChanged={onChanged} />).container;

const setUp = (): void => {
  vi.resetAllMocks();
  window.sessionStorage.clear();
  vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
  vi.spyOn(notifications, "show").mockImplementation(() => "");
  vi.mocked(api.listHabits).mockResolvedValue(
    makeHabitList({ habits: [makeHabit(), makeHabit({ id: "h2", name: "Skips tests" })] }),
  );
  vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase()]);
};

const tearDown = (): void => {
  vi.restoreAllMocks();
  window.location.hash = "";
};

const options = (): (string | null)[] =>
  Array.from(screen.getByLabelText("Move to").querySelectorAll("option"), (option) => option.textContent);

describe("HabitDetail", () => {
  beforeEach(setUp);
  afterEach(tearDown);

  it("shows the habit and its cases", async () => {
    renderDetail();
    expect(
      await screen.findByRole("heading", { name: "Guesses instead of reading" }),
    ).toBeInTheDocument();
    expect(screen.getByText("It states a fact it did not check.")).toBeInTheDocument();
    expect(screen.getByText("No file was read")).toBeInTheDocument();
    expect(screen.getByText("A question to the user")).toBeInTheDocument();
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(screen.getByText("Back").closest("a")).toHaveAttribute("href", "#/activity/habits");
    expect(api.listHabitCases).toHaveBeenCalledWith(
      { habitId: "h1", verdict: "counted", limit: 20 },
      expect.any(AbortSignal),
    );
  });

  it("lists the corrections without a habit", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase({ habit_id: null })]);
    renderDetail("none");
    expect(await screen.findByRole("heading", { name: "No habit fits" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(options()).toEqual(["Choose a habit", "Guesses instead of reading", "Skips tests"]);
    expect(api.listHabitCases).toHaveBeenCalledWith(
      { noHabit: true, verdict: "counted", limit: 20 },
      expect.any(AbortSignal),
    );
  });

  it("puts a not correction back as a correction", async () => {
    const user = userEvent.setup();
    vi.mocked(api.listHabitCases).mockResolvedValue([
      makeHabitCase({ habit_id: null, verdict: "not_correction" }),
    ]);
    vi.mocked(api.decideHabitCase).mockResolvedValue(makeHabitCase());
    renderDetail("not-corrections");
    await screen.findByRole("heading", { name: "Not a correction" });
    expect(screen.queryByLabelText("Move to")).toBeNull();
    await user.click(screen.getByRole("button", { name: "It was a correction" }));
    expect(options()).toEqual([
      "Choose a habit",
      "Guesses instead of reading",
      "Skips tests",
      "No habit fits",
    ]);
    await user.selectOptions(screen.getByLabelText("Move to"), "No habit fits");
    expect(api.decideHabitCase).toHaveBeenCalledWith("c1", { habit_id: null, verdict: "counted" });
    expect(api.listHabitCases).toHaveBeenCalledWith(
      { verdict: "not_correction", limit: 20 },
      expect.any(AbortSignal),
    );
  });

  it("loads more before the last case", async () => {
    const user = userEvent.setup();
    const page: HabitCase[] = Array.from({ length: 20 }, (_, index) =>
      makeHabitCase({
        id: `c${String(index)}`,
        at: `2026-12-22T10:00:${String(59 - index)}Z`,
      }),
    );
    vi.mocked(api.listHabitCases).mockImplementation((query) =>
      Promise.resolve(
        query.before === undefined ? page : [makeHabitCase({ id: "old", user: "An older one" })],
      ),
    );
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByText("An older one")).toBeInTheDocument();
    expect(api.listHabitCases).toHaveBeenLastCalledWith(
      { habitId: "h1", verdict: "counted", limit: 20, before: "2026-12-22T10:00:40Z", beforeId: "c19" },
      expect.any(AbortSignal),
    );
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("says when cases appear", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([]);
    renderDetail();
    expect(await screen.findByRole("heading", { name: "No cases" })).toBeInTheDocument();
    expect(
      screen.getByText("Cases appear after the nightly run has read the sessions."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("says when the habit does not exist", async () => {
    renderDetail("gone");
    expect(await screen.findByText("This habit does not exist.")).toBeInTheDocument();
  });

  it("shows the load error", async () => {
    vi.mocked(api.listHabitCases).mockRejectedValue(new Error("down"));
    renderDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });
});

describe("HabitCaseItem", () => {
  beforeEach(setUp);
  afterEach(tearDown);

  it("folds the context and links to the session", async () => {
    renderDetail();
    const before = await screen.findByText("What came before");
    expect(before.closest("details")).not.toHaveAttribute("open");
    expect(before.closest("details")).toHaveTextContent("AskedFix the build");
    expect(before.closest("details")).toHaveTextContent("Didmake build");
    expect(before.closest("details")).toHaveTextContent("It is fixed.");
    expect(screen.getByText("What came after").closest("details")).not.toHaveAttribute("open");
    expect(screen.getByText("You did not run it.").closest("details")).toBeNull();
    expect(screen.getByText(/alpha-project/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open in session" })).toHaveAttribute(
      "href",
      "#/activity/sessions/x1",
    );
    expect(screen.queryByText("Checked by you")).toBeNull();
  });

  it("marks a decided case and shows session text without html", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([
      makeHabitCase({
        user: "<script>x()</script> ![a](https://example.invalid/a.png)",
        asked: "",
        did: "",
        said: "",
        afterward: "",
        decided_at: "2026-12-23T03:00:00Z",
      }),
    ]);
    const container = renderDetail();
    expect(await screen.findByText("Checked by you")).toBeInTheDocument();
    expect(screen.queryByText("What came before")).toBeNull();
    expect(screen.queryByText("What came after")).toBeNull();
    expect(container.querySelector("img, script")).toBeNull();
  });

  it("names the habit it could also be", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase({ second_habit_id: "h2" })]);
    renderDetail();
    expect(await screen.findByText("Could also be: Skips tests")).toBeInTheDocument();
  });

  it("moves a case, which leaves the list, and reloads the counts", async () => {
    const user = userEvent.setup();
    vi.mocked(api.decideHabitCase).mockResolvedValue(makeHabitCase({ habit_id: "h2" }));
    renderDetail();
    await screen.findByText("You did not run it.");
    expect(options()).toEqual(["Choose a habit", "Skips tests", "No habit fits"]);
    vi.mocked(api.listHabitCases).mockResolvedValue([]);
    await user.selectOptions(screen.getByLabelText("Move to"), "Skips tests");
    expect(api.decideHabitCase).toHaveBeenCalledWith("c1", { habit_id: "h2", verdict: "counted" });
    await waitFor(() => {
      expect(screen.queryByText("You did not run it.")).toBeNull();
    });
    expect(onChanged).toHaveBeenCalled();
  });

  it("marks a case as not a correction", async () => {
    const user = userEvent.setup();
    vi.mocked(api.decideHabitCase).mockResolvedValue(makeHabitCase());
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Not a correction" }));
    expect(api.decideHabitCase).toHaveBeenCalledWith("c1", {
      habit_id: null,
      verdict: "not_correction",
    });
    expect(onChanged).toHaveBeenCalled();
  });

  it("keeps the case and shows why the action failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.decideHabitCase).mockRejectedValue(new Error("store busy"));
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Not a correction" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("store busy");
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("deletes a case after confirming and reloads the cases", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteHabitCase).mockResolvedValue(undefined);
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("dialog", { name: "Delete this case?" });
    expect(dialog).toHaveTextContent(
      "Its text is removed for good and it no longer counts. The session itself stays, if it still exists.",
    );
    vi.mocked(api.listHabitCases).mockResolvedValue([]);
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));
    expect(api.deleteHabitCase).toHaveBeenCalledWith("c1");
    await waitFor(() => {
      expect(screen.queryByText("You did not run it.")).toBeNull();
    });
    expect(api.listHabitCases).toHaveBeenCalledTimes(2);
    expect(notifications.show).toHaveBeenCalledWith({ color: "green", message: "Deleted" });
    expect(onChanged).toHaveBeenCalled();
  });

  it("sends nothing when the deletion is cancelled", async () => {
    const user = userEvent.setup();
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(api.deleteHabitCase).not.toHaveBeenCalled();
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("keeps the case and shows why the deletion failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteHabitCase).mockRejectedValue(new Error("store busy"));
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("dialog", { name: "Delete this case?" });
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("The case could not be deleted");
    expect(alert).toHaveTextContent("store busy");
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(onChanged).not.toHaveBeenCalled();
  });
});

describe("HabitForm", () => {
  beforeEach(setUp);
  afterEach(tearDown);

  it("saves the habit with one entry per line", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveHabit).mockResolvedValue(makeHabit());
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Guesses");
    await user.type(screen.getByLabelText("Signs"), "{Enter}{Enter}  No test ran ");
    await user.clear(screen.getByLabelText("Not this"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveHabit).toHaveBeenCalledWith("h1", {
      name: "Guesses",
      definition: "It states a fact it did not check.",
      signs: ["No file was read", "No test ran"],
      not_this: [],
    });
    expect(await screen.findByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(onChanged).toHaveBeenCalled();
    expect(api.listHabits).toHaveBeenCalledTimes(2);
  });

  it("keeps the form when the save fails and drops it on cancel", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveHabit).mockRejectedValue(new Error("name taken"));
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.type(screen.getByLabelText("Name"), "!");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("name taken");
    expect(screen.getByLabelText("Name")).toHaveValue("Guesses instead of reading!");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByLabelText("Name")).toBeNull();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("opens again with a stored draft", async () => {
    window.sessionStorage.setItem(
      `session:draft:${window.location.pathname} habit:h1`,
      JSON.stringify({ name: "Draft name", definition: "d", signs: "s", notThis: "" }),
    );
    renderDetail();
    expect(await screen.findByLabelText("Name")).toHaveValue("Draft name");
  });
});
