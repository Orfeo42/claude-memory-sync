import { notifications } from "@mantine/notifications";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { makeHabit, makeHabitCase, makeHabitList, makeHabitWeek, makeListedHabit } from "../testData";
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
    makeHabitList({ habits: [makeListedHabit(), makeListedHabit({ id: "h2", name: "Skips tests" })] }),
  );
  vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase()]);
};

const openCases = async (): Promise<void> => {
  await userEvent.setup().click(await screen.findByText("Show 4 cases"));
};

const openDetail = async (): Promise<HTMLElement> => {
  const container = renderDetail();
  await openCases();
  return container;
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

  it("shows the habit from top to bottom", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ trend: "worse" })] }),
    );
    renderDetail();
    expect(
      await screen.findByRole("heading", { name: "Guesses instead of reading" }),
    ).toBeInTheDocument();
    const inOrder = [
      screen.getByRole("heading", { name: "Guesses instead of reading" }),
      screen.getByText("Getting worse"),
      screen.getByRole("heading", { name: "What goes wrong" }),
      screen.getByText("It states a fact it did not check."),
      screen.getByRole("heading", { name: "What to do instead" }),
      screen.getByText("Read the file first."),
      screen.getByRole("heading", { name: "Over time" }),
      screen.getByText(
        "The graph needs two full weeks with at least 50 messages each, counted from the week after the habit was added.",
      ),
      screen.getByRole("button", { name: "Edit" }),
      screen.getByText("How it is recognised"),
      screen.getByText("Show 4 cases"),
    ];
    for (const [index, element] of inOrder.slice(1).entries()) {
      expect(inOrder[index]?.compareDocumentPosition(element)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    }
    const recognised = screen.getByText("How it is recognised").closest("details");
    expect(recognised).not.toHaveAttribute("open");
    expect(recognised).toHaveTextContent("SignsNo file was read");
    expect(recognised).toHaveTextContent("Not thisA question to the user");
    expect(screen.getByText("Back").closest("a")).toHaveAttribute("href", "#/activity/habits");
  });

  it("says when nothing is written on what to do instead", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ instead: "" })] }),
    );
    renderDetail();
    expect(await screen.findByText("Nothing written yet.")).toBeInTheDocument();
  });

  it("asks for the cases only once they are opened", async () => {
    renderDetail();
    const summary = await screen.findByText("Show 4 cases");
    expect(summary.closest("details")).not.toHaveAttribute("open");
    expect(api.listHabitCases).not.toHaveBeenCalled();
    await openCases();
    expect(await screen.findByText("You did not run it.")).toBeInTheDocument();
    expect(api.listHabitCases).toHaveBeenCalledWith(
      { habitId: "h1", verdict: "counted", limit: 20 },
      expect.any(AbortSignal),
    );
  });

  it("names the total of the server even when the weeks say something else", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ cases: 24 })], weeks: [] }),
    );
    renderDetail();
    expect(await screen.findByText("Show 24 cases")).toBeInTheDocument();
  });

  it("names one case in the singular", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({ habits: [makeListedHabit({ cases: 1 })] }),
    );
    renderDetail();
    expect(await screen.findByText("Show 1 case")).toBeInTheDocument();
  });

  it("shows the graph and the table of the corrections without a habit", async () => {
    vi.mocked(api.listHabits).mockResolvedValue(
      makeHabitList({
        weeks: [makeHabitWeek({ start: "2026-12-14" }), makeHabitWeek({ start: "2026-12-21" })],
      }),
    );
    renderDetail("none");
    expect(await screen.findByRole("heading", { name: "Over time" })).toBeInTheDocument();
    expect(
      screen.getByText("Corrections per 100 messages: week of 14 Dec: 0.5, week of 21 Dec: 0.5"),
    ).toBeInTheDocument();
    expect(screen.getByText("Show as table")).toBeInTheDocument();
    const rows = within(screen.getByRole("table", { hidden: true }))
      .getAllByRole("row", { hidden: true })
      .slice(1)
      .map((row) => within(row).getAllByRole("cell", { hidden: true }).map((cell) => cell.textContent));
    expect(rows).toEqual([
      ["14 Dec", "200", "1", "0.5"],
      ["21 Dec", "200", "1", "0.5"],
    ]);
  });

  it("shows no graph for the cases that are not a correction", async () => {
    renderDetail("not-corrections");
    expect(await screen.findByRole("heading", { name: "Cases" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Over time" })).toBeNull();
  });

  it("shows the load error of the habits", async () => {
    vi.mocked(api.listHabits).mockRejectedValue(new Error("down"));
    renderDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("lists the corrections without a habit", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase({ habit_id: null })]);
    renderDetail("none");
    expect(await screen.findByRole("heading", { name: "No habit fits" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "What goes wrong" })).toBeNull();
    await screen.findByLabelText("Move to");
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
    const restore = await screen.findByRole("button", { name: "It was a correction" });
    expect(screen.queryByLabelText("Move to")).toBeNull();
    await user.click(restore);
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
    await openDetail();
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
    await openDetail();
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

  it("shows the load error of the cases", async () => {
    vi.mocked(api.listHabitCases).mockRejectedValue(new Error("down"));
    await openDetail();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });
});

describe("HabitCaseItem", () => {
  beforeEach(setUp);
  afterEach(tearDown);

  it("folds the context and links to the session", async () => {
    await openDetail();
    const before = await screen.findByText("What came before");
    expect(before.closest("details")).not.toHaveAttribute("open");
    expect(before.closest("details")).toHaveTextContent("AskedFix the build");
    expect(before.closest("details")).toHaveTextContent("Didmake build");
    expect(before.closest("details")).toHaveTextContent("It is fixed.");
    expect(screen.getByText("What came after").closest("details")).not.toHaveAttribute("open");
    expect(screen.getByText("You did not run it.").closest("details")).toBe(
      screen.getByText("Show 4 cases").closest("details"),
    );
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
    const container = await openDetail();
    expect(await screen.findByText("Checked by you")).toBeInTheDocument();
    expect(screen.queryByText("What came before")).toBeNull();
    expect(screen.queryByText("What came after")).toBeNull();
    expect(container.querySelector("img, script")).toBeNull();
  });

  it("names the habit it could also be", async () => {
    vi.mocked(api.listHabitCases).mockResolvedValue([makeHabitCase({ second_habit_id: "h2" })]);
    await openDetail();
    expect(await screen.findByText("Could also be: Skips tests")).toBeInTheDocument();
  });

  it("moves a case, which leaves the list, and reloads the counts", async () => {
    const user = userEvent.setup();
    vi.mocked(api.decideHabitCase).mockResolvedValue(makeHabitCase({ habit_id: "h2" }));
    await openDetail();
    await screen.findByText("You did not run it.");
    expect(options()).toEqual(["Choose a habit", "Skips tests", "No habit fits"]);
    vi.mocked(api.listHabitCases).mockResolvedValue([]);
    await user.selectOptions(screen.getByLabelText("Move to"), "Skips tests");
    expect(api.decideHabitCase).toHaveBeenCalledWith("c1", { habit_id: "h2", verdict: "counted" });
    await waitFor(() => {
      expect(screen.queryByText("You did not run it.")).toBeNull();
    });
    expect(onChanged).toHaveBeenCalled();
    expect(screen.getByText("Show 4 cases").closest("details")).toHaveAttribute("open");
    expect(screen.getByRole("heading", { name: "No cases" })).toBeInTheDocument();
  });

  it("marks a case as not a correction", async () => {
    const user = userEvent.setup();
    vi.mocked(api.decideHabitCase).mockResolvedValue(makeHabitCase());
    await openDetail();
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
    await openDetail();
    await user.click(await screen.findByRole("button", { name: "Not a correction" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("store busy");
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("deletes a case after confirming and reloads the cases", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteHabitCase).mockResolvedValue(undefined);
    await openDetail();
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
    expect(screen.getByText("Show 4 cases").closest("details")).toHaveAttribute("open");
    expect(onChanged).toHaveBeenCalled();
  });

  it("sends nothing when the deletion is cancelled", async () => {
    const user = userEvent.setup();
    await openDetail();
    await user.click(await screen.findByRole("button", { name: "Delete" }));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(api.deleteHabitCase).not.toHaveBeenCalled();
    expect(screen.getByText("You did not run it.")).toBeInTheDocument();
    expect(onChanged).not.toHaveBeenCalled();
  });

  it("keeps the case and shows why the deletion failed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.deleteHabitCase).mockRejectedValue(new Error("store busy"));
    await openDetail();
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
    await user.clear(screen.getByLabelText("What to do instead"));
    await user.type(screen.getByLabelText("What to do instead"), "Open the file.");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveHabit).toHaveBeenCalledWith("h1", {
      name: "Guesses",
      definition: "It states a fact it did not check.",
      instead: "Open the file.",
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

  it("limits what to do instead to 2000 characters", async () => {
    const user = userEvent.setup();
    renderDetail();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    expect(screen.getByLabelText("What to do instead")).toHaveAttribute("maxlength", "2000");
  });

  it("opens again with a stored draft", async () => {
    window.sessionStorage.setItem(
      `session:draft:${window.location.pathname} habit:h1`,
      JSON.stringify({ name: "Draft name", definition: "d", instead: "i", signs: "s", notThis: "" }),
    );
    renderDetail();
    expect(await screen.findByLabelText("Name")).toHaveValue("Draft name");
    expect(screen.getByLabelText("What to do instead")).toHaveValue("i");
  });

  it("loads an older draft without what to do instead with the saved text", async () => {
    window.sessionStorage.setItem(
      `session:draft:${window.location.pathname} habit:h1`,
      JSON.stringify({ name: "Draft name", definition: "d", signs: "s", notThis: "" }),
    );
    renderDetail();
    expect(await screen.findByLabelText("Name")).toHaveValue("Draft name");
    expect(screen.getByLabelText("What to do instead")).toHaveValue("Read the file first.");
  });
});
