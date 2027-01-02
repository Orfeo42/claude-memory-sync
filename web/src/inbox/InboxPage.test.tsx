import { notifications } from "@mantine/notifications";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { useRoute } from "../route";
import {
  makeDetail,
  makeHabit,
  makeHabitCase,
  makeHabitSuggestion,
  makeMixedProposal,
  makeProposal,
} from "../testData";
import type { Habit, HabitSuggestion, Proposal } from "../types";
import { testRender } from "../ui/testRender";
import { endSession } from "../ui/testSession";
import { InboxPage } from "./InboxPage";
import { POLL_MS } from "./proposal";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  listProposals: vi.fn(),
  getProposal: vi.fn(),
  decideProposal: vi.fn(),
  retryProposal: vi.fn(),
  chatProposal: vi.fn(),
  applyRevision: vi.fn(),
  getLibraryFile: vi.fn(),
  listHabitSuggestions: vi.fn(),
  getHabitSuggestion: vi.fn(),
  decideHabitSuggestion: vi.fn(),
}));

const first = makeProposal({ id: "p1", name: "deploy-skill.md" });
const second = makeProposal({ id: "p4", name: "second.md" });
const failed = makeProposal({ id: "p2", name: "broken.md", status: "failed", error: "push rejected" });
const applying = makeProposal({ id: "p3", name: "running.md", status: "applying" });

const Harness = (): JSX.Element => {
  const route = useRoute();
  return route.section === "inbox" ? <InboxPage id={route.id} habit={route.habit} /> : <InboxPage id={null} />;
};

const serve = (proposals: readonly Proposal[]): void => {
  vi.mocked(api.listProposals).mockResolvedValue([...proposals]);
  vi.mocked(api.getProposal).mockImplementation((id) => {
    const found = proposals.find((proposal) => proposal.id === id);
    return Promise.resolve({ ...makeDetail({ id }), proposal: found ?? makeProposal({ id }) });
  });
};

const newHabit = makeHabitSuggestion({ id: "s1", name: "Skips the tests" });
const better = makeHabitSuggestion({
  id: "s2",
  kind: "definition",
  habit_id: "h1",
  name: "Guesses instead of reading",
  definition: "It states a fact without any check.",
  instead: "Read the file first.",
  signs: ["No file was read"],
  not_this: ["A question to the user"],
  case_ids: ["c1"],
});

const serveHabits = (
  suggestions: readonly HabitSuggestion[],
  habit: Habit = makeHabit(),
  habitChanged = false,
): void => {
  vi.mocked(api.listHabitSuggestions).mockResolvedValue([...suggestions]);
  vi.mocked(api.getHabitSuggestion).mockImplementation((id) => {
    const suggestion = suggestions.find((item) => item.id === id) ?? makeHabitSuggestion({ id });
    return Promise.resolve({
      suggestion,
      habit: suggestion.kind === "definition" ? habit : null,
      cases: [makeHabitCase()],
      habit_changed: habitChanged,
    });
  });
};

const detailOf = async (name: string): Promise<HTMLElement> =>
  screen.findByRole("article", { name });

const narrowScreen = (): void => {
  const original = window.matchMedia.bind(window);
  vi.spyOn(window, "matchMedia").mockImplementation((query) =>
    Object.assign(original(query), { matches: query.includes("max-width: 61.99em") }),
  );
};

describe("InboxPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    window.location.hash = "#/inbox";
    vi.spyOn(notifications, "show").mockReturnValue("");
    serve([first, second, failed, applying]);
    serveHabits([]);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("lists proposals with readable names and opens the first waiting one", async () => {
    testRender(<Harness />);
    const list = await screen.findByRole("list", { name: "Proposals" });
    expect(within(list).getByRole("link", { name: "deploy-skill" })).toBeInTheDocument();
    expect(within(list).getByText("push rejected")).toBeInTheDocument();
    expect(within(list).getByRole("link", { name: "running" })).toBeInTheDocument();
    expect(await detailOf("deploy-skill")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox/p1");
  });

  it("opens a linked proposal that is not in the list", async () => {
    window.location.hash = "#/inbox/zz";
    testRender(<Harness />);
    expect(await detailOf("Deploy skill")).toBeInTheDocument();
    expect(api.getProposal).toHaveBeenCalledWith("zz", expect.any(AbortSignal));
  });

  it("shows the empty state", async () => {
    serve([]);
    testRender(<Harness />);
    expect(await screen.findByText("All caught up")).toBeInTheDocument();
  });

  it("opens the first failed proposal when nothing is pending", async () => {
    serve([applying, failed]);
    testRender(<Harness />);
    expect(await detailOf("broken")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox/p2");
    expect(screen.queryByText("All caught up")).toBeNull();
  });

  it("is caught up when only running proposals are left", async () => {
    serve([applying]);
    testRender(<Harness />);
    expect(await screen.findByText("All caught up")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox");
  });

  it("shows the file counts the server sends", async () => {
    serve([makeProposal({ file_count: 7, deleted_count: 3 })]);
    testRender(<Harness />);
    const list = await screen.findByRole("list", { name: "Proposals" });
    expect(list).toHaveTextContent("7 files, 3 deleted");
  });

  it("shows a load error with retry", async () => {
    vi.mocked(api.listProposals).mockRejectedValue(new Error("boom"));
    testRender(<Harness />);
    expect(await screen.findByText("boom")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
  });

  it("sends the status filter to the API", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(api.listProposals).toHaveBeenLastCalledWith(undefined, expect.any(AbortSignal));
    serve([]);
    await user.selectOptions(screen.getByLabelText("Show"), "rejected");
    expect(await screen.findByText("Nothing here")).toBeInTheDocument();
    expect(api.listProposals).toHaveBeenLastCalledWith("rejected", expect.any(AbortSignal));
  });

  it("moves the selection with the arrow keys", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    screen.getByRole("link", { name: "deploy-skill" }).focus();
    await user.keyboard("{ArrowDown}");
    expect(await detailOf("second")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "second" })).toHaveFocus();
    await user.keyboard("{ArrowUp}");
    expect(await detailOf("deploy-skill")).toBeInTheDocument();
  });

  it("shows the files and the collapsed history without an empty why", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    const detail = await detailOf("deploy-skill");
    expect(within(detail).queryByRole("heading", { name: "Why" })).toBeNull();
    expect(within(detail).queryByRole("radio", { name: "Changes" })).toBeNull();
    expect(within(detail).getByRole("heading", { name: "Deploy steps" })).toBeInTheDocument();
    await user.click(within(detail).getByRole("radio", { name: "Source" }));
    expect(within(detail).getByText("# Deploy steps")).toBeInTheDocument();
    await user.click(within(detail).getByRole("button", { name: "History (1)" }));
    expect(within(detail).getByText(/new → pending by dream/)).toBeInTheDocument();
  });

  it("opens a changed file on its changes and can switch views", async () => {
    serve([
      makeProposal({
        source_flow: "daily-synth",
        reason: "because",
        files: [{ target_path: "a.md", content: "# Title", change: "changed", diff: "@@ -1 +1 @@\n-old\n+# Title\n" }],
      }),
    ]);
    const user = userEvent.setup();
    testRender(<Harness />);
    const detail = await detailOf("Deploy skill");
    expect(within(detail).getByRole("heading", { name: "Why" })).toBeInTheDocument();
    expect(detail).toHaveTextContent("from Daily synthesis");
    expect(within(detail).getByText("Changed")).toBeInTheDocument();
    expect(within(detail).getByRole("region", { name: "Changes to a.md" })).toHaveTextContent("-old");
    await user.click(within(detail).getByRole("radio", { name: "Rendered" }));
    expect(within(detail).getByRole("heading", { name: "Title" })).toBeInTheDocument();
    expect(within(detail).queryByRole("region", { name: "Changes to a.md" })).toBeNull();
  });

  it("opens a new file on the rendered view", async () => {
    serve([
      makeProposal({
        files: [{ target_path: "a.md", content: "# Title", change: "new", diff: "" }],
      }),
    ]);
    testRender(<Harness />);
    const detail = await detailOf("Deploy skill");
    expect(within(detail).getByText("New")).toBeInTheDocument();
    expect(within(detail).getByRole("radio", { name: "Rendered" })).toBeChecked();
  });

  it("labels an unchanged file and shows no label when unknown", async () => {
    serve([
      makeProposal({
        files: [
          { target_path: "a.md", content: "a", change: "unchanged", diff: "" },
          { target_path: "b.md", content: "b", change: "", diff: "" },
        ],
      }),
    ]);
    testRender(<Harness />);
    const detail = await detailOf("Deploy skill");
    expect(within(detail).getAllByText("No change")).toHaveLength(1);
    expect(within(detail).queryByText("Changed")).toBeNull();
    expect(within(detail).queryByText("New")).toBeNull();
  });

  it("shows the diff of a deleted file instead of loading it", async () => {
    serve([
      makeProposal({
        files: [{ target_path: "a.md", content: "", delete: true, change: "deleted", diff: "@@ -1 +0,0 @@\n-gone\n" }],
      }),
    ]);
    testRender(<Harness />);
    const detail = await detailOf("Deploy skill");
    expect(within(detail).getByText("Deleted")).toBeInTheDocument();
    expect(within(detail).getByRole("region", { name: "Changes to a.md" })).toHaveTextContent("-gone");
    expect(within(detail).queryByRole("button", { name: "Show the file that is removed" })).toBeNull();
  });

  it("shows frontmatter as text in the rendered view", async () => {
    serve([makeProposal({ files: [{ target_path: "a.md", content: "---\npaths: x\n---\nBody" }] })]);
    testRender(<Harness />);
    expect(await screen.findByText(/paths: x/)).toBeInTheDocument();
    expect(screen.getByText("Body")).toBeInTheDocument();
  });

  it("shows a deleted file, its note, the reason and loads it on request", async () => {
    const mixed = makeMixedProposal();
    serve([mixed]);
    vi.mocked(api.getLibraryFile).mockResolvedValue({
      path: "global/skills/beta/SKILL.md",
      content: "# Beta steps",
      sha256: "abc",
      siblings: [],
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    const detail = await detailOf("Swap skills");
    const list = screen.getByRole("list", { name: "Proposals" });
    expect(list).toHaveTextContent("2 files, 1 deleted");
    expect(within(list).getByTitle(mixed.reason ?? "")).toBeInTheDocument();
    expect(within(detail).getByText("Changed")).toBeInTheDocument();
    expect(within(detail).getByText("merged into `alpha`")).toBeInTheDocument();
    expect(api.getLibraryFile).not.toHaveBeenCalled();
    await user.click(within(detail).getByRole("button", { name: "Show the file that is removed" }));
    expect(await within(detail).findByText("# Beta steps")).toBeInTheDocument();
    expect(api.getLibraryFile).toHaveBeenCalledWith(
      "global/skills/beta/SKILL.md",
      expect.any(AbortSignal),
    );
  });

  it("says the removed file no longer exists on a 404", async () => {
    serve([makeMixedProposal()]);
    vi.mocked(api.getLibraryFile).mockRejectedValue(new api.ApiError("not found", 404));
    const user = userEvent.setup();
    testRender(<Harness />);
    await user.click(await screen.findByRole("button", { name: "Show the file that is removed" }));
    expect(await screen.findByText("The file no longer exists.")).toBeInTheDocument();
  });

  it("approves and moves to the next waiting proposal", async () => {
    vi.mocked(api.decideProposal).mockResolvedValue({ proposal: first, apply_started: true });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(api.decideProposal).toHaveBeenCalledWith("p1", "approve", "");
    expect(await detailOf("second")).toBeInTheDocument();
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Proposal approved, apply started" }),
    );
  });

  it("rejects with a reason and ends caught up", async () => {
    serve([first]);
    vi.mocked(api.decideProposal).mockImplementation(() => {
      serve([]);
      return Promise.resolve({ proposal: first, apply_started: false });
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    await user.click(screen.getByRole("button", { name: "Reject" }));
    await user.type(screen.getByLabelText("Reason (optional)"), " no need ");
    await user.click(screen.getByRole("button", { name: "Reject proposal" }));
    expect(api.decideProposal).toHaveBeenCalledWith("p1", "reject", "no need");
    expect(await screen.findByText("All caught up")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox");
  });

  it("notifies when a decision fails", async () => {
    vi.mocked(api.decideProposal).mockRejectedValue(new Error("not pending"));
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    await user.click(screen.getByRole("button", { name: "Approve" }));
    await waitFor(() => {
      expect(notifications.show).toHaveBeenCalledWith(
        expect.objectContaining({ message: "not pending" }),
      );
    });
  });

  it("shows the error of a failed proposal and retries it", async () => {
    window.location.hash = "#/inbox/p2";
    vi.mocked(api.retryProposal).mockResolvedValue({ proposal: failed, apply_started: true });
    const user = userEvent.setup();
    testRender(<Harness />);
    const detail = await detailOf("broken");
    expect(within(detail).getByText("push rejected")).toBeInTheDocument();
    await user.click(within(detail).getByRole("button", { name: "Retry" }));
    expect(api.retryProposal).toHaveBeenCalledWith("p2");
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Proposal retried, apply started" }),
    );
  });

  it("polls a proposal that is being applied", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    window.location.hash = "#/inbox/p3";
    testRender(<Harness />);
    expect(await screen.findByText(/Applying the change/)).toBeInTheDocument();
    serve([makeProposal({ id: "p3", name: "running.md", status: "applied" })]);
    await vi.advanceTimersByTimeAsync(POLL_MS);
    await waitFor(() => {
      expect(screen.queryByText(/Applying the change/)).toBeNull();
    });
  });

  it("chats with the chosen model and keeps the history per proposal", async () => {
    vi.mocked(api.chatProposal).mockResolvedValue("first reply");
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    await user.selectOptions(screen.getByLabelText("Model"), "opus");
    await user.type(screen.getByLabelText("Message"), "shorten it");
    await user.click(screen.getByRole("button", { name: "Send" }));
    expect(api.chatProposal).toHaveBeenCalledWith("p1", "shorten it", "opus", []);
    expect(await screen.findByText("first reply")).toBeInTheDocument();

    await user.click(screen.getByRole("link", { name: "second" }));
    await detailOf("second");
    expect(screen.queryByText("first reply")).toBeNull();
    await user.click(screen.getByRole("link", { name: "deploy-skill" }));
    await detailOf("deploy-skill");

    vi.mocked(api.chatProposal).mockResolvedValue("second reply");
    await user.type(screen.getByLabelText("Message"), "again{Enter}");
    expect(api.chatProposal).toHaveBeenLastCalledWith("p1", "again", "opus", [
      { role: "user", content: "shorten it" },
      { role: "assistant", content: "first reply" },
    ]);
  });

  it("applies the last revision and reloads the files", async () => {
    const reply = "===FILE: global/skills/deploy.md===\nnew\n===END===";
    vi.mocked(api.chatProposal).mockResolvedValue(reply);
    const revised = makeProposal({
      name: "deploy-skill.md",
      files: [{ target_path: "global/skills/deploy.md", content: "revised body" }],
    });
    vi.mocked(api.applyRevision).mockImplementation(() => {
      serve([revised]);
      return Promise.resolve({ applied: ["global/skills/deploy.md"], proposal: revised });
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(screen.queryByRole("button", { name: "Apply revision" })).toBeNull();
    await user.type(screen.getByLabelText("Message"), "rewrite");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await user.click(await screen.findByRole("button", { name: "Apply revision" }));
    expect(api.applyRevision).toHaveBeenCalledWith("p1", reply);
    expect(await screen.findByText("revised body")).toBeInTheDocument();
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Revision applied to 1 file(s)" }),
    );
  });

  it("works as two steps on a narrow screen", async () => {
    narrowScreen();
    const user = userEvent.setup();
    testRender(<Harness />);
    await screen.findByRole("list", { name: "Proposals" });
    expect(screen.queryByRole("article")).toBeNull();
    await user.click(screen.getByRole("link", { name: "second" }));
    await detailOf("second");
    expect(screen.queryByRole("list", { name: "Proposals" })).toBeNull();
    await user.click(screen.getByRole("link", { name: /Back to the list/ }));
    expect(await screen.findByRole("list", { name: "Proposals" })).toBeInTheDocument();
  });

  it("brings back the discussion, the model and the typed message after the session ended", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatProposal).mockResolvedValue("because");
    testRender(<Harness />);
    await detailOf("deploy-skill");
    await user.selectOptions(screen.getByLabelText("Model"), "opus");
    await user.type(screen.getByRole("textbox", { name: "Message" }), "why{Enter}");
    await screen.findByText("because");
    await user.type(screen.getByRole("textbox", { name: "Message" }), "and then");
    await endSession();
    cleanup();

    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(screen.getByText("because")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("and then");
    expect(screen.getByLabelText("Model")).toHaveValue("opus");
    expect(api.chatProposal).toHaveBeenCalledOnce();
    window.sessionStorage.clear();
  });

  it("drops a stored discussion of the wrong shape", async () => {
    window.sessionStorage.setItem(
      "session:draft:/ inbox",
      JSON.stringify({ chats: { p1: { messages: "no" } }, model: "opus" }),
    );
    window.sessionStorage.setItem("session:draft:/ message:p1", "7");
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("");
    expect(screen.getByLabelText("Model")).toHaveValue("sonnet");
    expect(window.sessionStorage.getItem("session:draft:/ inbox")).toBeNull();
  });

  it("returns an unanswered message to the input once, before the typed text", async () => {
    const user = userEvent.setup();
    window.sessionStorage.setItem(
      "session:draft:/ inbox",
      JSON.stringify({
        chats: {
          p1: {
            messages: [
              { id: 1, role: "user", content: "why" },
              { id: 2, role: "assistant", content: "because" },
              { id: 3, role: "user", content: "and then" },
            ],
            busy: true,
          },
        },
        model: "sonnet",
      }),
    );
    window.sessionStorage.setItem("session:draft:/ message:p1", JSON.stringify("typed"));
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("and then\ntyped");
    expect(screen.getByText("because")).toBeInTheDocument();
    expect(screen.queryByText("and then", { selector: "p" })).toBeNull();
    await user.click(screen.getByRole("link", { name: "second" }));
    await user.click(await screen.findByRole("button", { name: "Discard edit" }));
    await detailOf("second");
    await user.click(screen.getByRole("link", { name: "deploy-skill" }));
    await detailOf("deploy-skill");
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("");
  });

  it("shows no habit list and no title for changes without suggestions", async () => {
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(screen.queryByRole("list", { name: "Habits" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Changes" })).toBeNull();
  });

  it("lists suggestions above the changes and opens the first waiting one", async () => {
    serveHabits([newHabit, better]);
    testRender(<Harness />);
    const list = await screen.findByRole("list", { name: "Habits" });
    expect(within(list).getByText("new habit")).toBeInTheDocument();
    expect(within(list).getByText("better definition")).toBeInTheDocument();
    expect(list).toHaveTextContent("2 cases");
    expect(list).toHaveTextContent("1 case");
    expect(within(list).getAllByTitle("It came up again.")).toHaveLength(2);
    expect(screen.getByRole("heading", { name: "Changes" })).toBeInTheDocument();
    expect(await detailOf("Skips the tests")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox/habits/s1");
  });

  it("shows a new habit with its reason, texts and read-only cases", async () => {
    serveHabits([newHabit]);
    testRender(<Harness />);
    const detail = await detailOf("Skips the tests");
    expect(within(detail).getByText("Found in 2 checks")).toBeInTheDocument();
    expect(
      within(detail).getByText(
        "Approving adds the habit and moves these cases to it. Cases you already checked stay where they are. The trend of the habits that lose cases starts again.",
      ),
    ).toBeInTheDocument();
    expect(within(detail).getByRole("heading", { name: "What goes wrong" })).toBeInTheDocument();
    expect(within(detail).getByRole("heading", { name: "What to do instead" })).toBeInTheDocument();
    expect(within(detail).getByRole("heading", { name: "How it is recognised" })).toBeInTheDocument();
    expect(within(detail).getByText("No test command")).toBeInTheDocument();
    expect(within(detail).queryByText("Now")).toBeNull();
    expect(within(detail).getByText("Show 1 case")).toBeInTheDocument();
    expect(within(detail).getByText("You did not run it.")).toBeInTheDocument();
    expect(within(detail).queryByRole("button", { name: "Delete" })).toBeNull();
    expect(within(detail).queryByRole("button", { name: "Not a correction" })).toBeNull();
  });

  it("shows only the changed texts of a better definition as now and suggested", async () => {
    serveHabits([better]);
    testRender(<Harness />);
    const detail = await detailOf("Guesses instead of reading");
    expect(
      within(detail).getByText("Approving changes the definition. Later corrections are sorted with it, and the habit's trend starts again."),
    ).toBeInTheDocument();
    expect(within(detail).getByText("Now")).toBeInTheDocument();
    expect(within(detail).getByText("It states a fact it did not check.")).toBeInTheDocument();
    expect(within(detail).getByText("Suggested")).toBeInTheDocument();
    expect(within(detail).getByText("It states a fact without any check.")).toBeInTheDocument();
    expect(within(detail).queryByRole("heading", { name: "What to do instead" })).toBeNull();
    expect(within(detail).queryByRole("heading", { name: "How it is recognised" })).toBeNull();
    expect(screen.queryByText(/Found in/)).not.toBeInTheDocument();
  });

  it("warns above the reason when the habit was changed after the suggestion", async () => {
    serveHabits([better], makeHabit(), true);
    testRender(<Harness />);
    const detail = await detailOf("Guesses instead of reading");
    const alert = within(detail).getByRole("alert");
    expect(alert).toHaveTextContent("You changed this habit in the meantime");
    expect(alert).toHaveTextContent(
      "Approving replaces its texts with the suggested ones, also the parts you changed. Compare them below, or edit the suggestion first.",
    );
    expect(alert.compareDocumentPosition(within(detail).getByRole("heading", { name: "Why" }))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
  });

  it("does not warn when the habit is unchanged", async () => {
    serveHabits([better]);
    testRender(<Harness />);
    const detail = await detailOf("Guesses instead of reading");
    expect(within(detail).queryByText("You changed this habit in the meantime")).toBeNull();
  });

  it("shows the texts of an approved better definition although the habit has them now", async () => {
    window.location.hash = "#/inbox/habits/s2";
    const approved: HabitSuggestion = { ...better, status: "approved", decided_at: better.created_at };
    const { name, definition, instead, signs, not_this } = better;
    serveHabits([approved], { ...makeHabit(), name, definition, instead, signs, not_this });
    testRender(<Harness />);
    const detail = await detailOf("Guesses instead of reading");
    expect(within(detail).getByText("It states a fact without any check.")).toBeInTheDocument();
    expect(within(detail).getByText("Read the file first.")).toBeInTheDocument();
    expect(within(detail).getByText("No file was read")).toBeInTheDocument();
    expect(within(detail).queryByText("Now")).toBeNull();
  });

  it("approves without edits and opens the next suggestion", async () => {
    serveHabits([newHabit, better]);
    vi.mocked(api.decideHabitSuggestion).mockImplementation(() => {
      serveHabits([better]);
      return Promise.resolve(newHabit);
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("Skips the tests");
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(api.decideHabitSuggestion).toHaveBeenCalledWith("s1", true, null, "");
    expect(await detailOf("Guesses instead of reading")).toBeInTheDocument();
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Suggestion approved" }),
    );
  });

  it("approves the edited text without asking to discard it", async () => {
    serveHabits([newHabit]);
    vi.mocked(api.decideHabitSuggestion).mockImplementation(() => {
      serveHabits([]);
      return Promise.resolve(newHabit);
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("Skips the tests");
    await user.click(screen.getByRole("button", { name: "Edit before approving" }));
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Runs no test");
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(api.decideHabitSuggestion).toHaveBeenCalledWith(
      "s1",
      true,
      {
        name: "Runs no test",
        definition: newHabit.definition,
        instead: newHabit.instead,
        signs: newHabit.signs,
        not_this: newHabit.not_this,
      },
      "",
    );
    expect(await detailOf("deploy-skill")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Discard edit" })).toBeNull();
  });

  it("asks before leaving an edited suggestion", async () => {
    serveHabits([newHabit]);
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("Skips the tests");
    await user.click(screen.getByRole("button", { name: "Edit before approving" }));
    await user.type(screen.getByLabelText("Name"), " more");
    await user.click(screen.getByRole("link", { name: "second" }));
    expect(await screen.findByRole("button", { name: "Discard edit" })).toBeInTheDocument();
  });

  it("brings back a stored edit of a suggestion", async () => {
    serveHabits([newHabit]);
    window.sessionStorage.setItem(
      "session:draft:/ suggestion:s1",
      JSON.stringify({ name: "Kept name", definition: "d", instead: "i", signs: "", notThis: "" }),
    );
    testRender(<Harness />);
    await detailOf("Skips the tests");
    expect(screen.getByLabelText("Name")).toHaveValue("Kept name");
  });

  it("rejects a suggestion with a reason", async () => {
    serve([]);
    serveHabits([newHabit]);
    vi.mocked(api.decideHabitSuggestion).mockImplementation(() => {
      serveHabits([]);
      return Promise.resolve(newHabit);
    });
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("Skips the tests");
    await user.click(screen.getByRole("button", { name: "Reject" }));
    await user.type(screen.getByLabelText("Reason (optional)"), " not real ");
    await user.click(screen.getByRole("button", { name: "Reject suggestion" }));
    expect(api.decideHabitSuggestion).toHaveBeenCalledWith("s1", false, null, "not real");
    expect(await screen.findByText("All caught up")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox");
  });

  it("shows why a decision was refused", async () => {
    serveHabits([newHabit]);
    vi.mocked(api.decideHabitSuggestion).mockRejectedValue(
      new api.ApiError("a habit with that name exists", 409),
    );
    const user = userEvent.setup();
    testRender(<Harness />);
    const detail = await detailOf("Skips the tests");
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(await within(detail).findByText("a habit with that name exists")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/inbox/habits/s1");
  });

  it("shows the decision of a decided suggestion without buttons", async () => {
    window.location.hash = "#/inbox/habits/s1";
    serveHabits([
      makeHabitSuggestion({
        status: "rejected",
        decided_reason: "too broad",
        decided_at: "2026-12-31T10:00:00Z",
      }),
    ]);
    testRender(<Harness />);
    const detail = await detailOf("Skips the tests");
    expect(within(detail).getByRole("heading", { name: "Decision" })).toBeInTheDocument();
    expect(within(detail).getByText("too broad")).toBeInTheDocument();
    expect(within(detail).getByText(/Rejected/)).toBeInTheDocument();
    expect(within(detail).queryByRole("button", { name: "Approve" })).toBeNull();
    expect(within(detail).queryByRole("button", { name: "Reject" })).toBeNull();
    expect(within(detail).queryByRole("button", { name: "Edit before approving" })).toBeNull();
  });

  it("asks for the suggestions that match the filter", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("deploy-skill");
    expect(api.listHabitSuggestions).toHaveBeenLastCalledWith("pending", expect.any(AbortSignal));
    await user.selectOptions(screen.getByLabelText("Show"), "approved");
    expect(api.listHabitSuggestions).toHaveBeenLastCalledWith("approved", expect.any(AbortSignal));
    await user.selectOptions(screen.getByLabelText("Show"), "rejected");
    expect(api.listHabitSuggestions).toHaveBeenLastCalledWith("rejected", expect.any(AbortSignal));
    vi.mocked(api.listHabitSuggestions).mockClear();
    await user.selectOptions(screen.getByLabelText("Show"), "applied");
    await detailOf("deploy-skill");
    expect(api.listHabitSuggestions).not.toHaveBeenCalled();
    expect(screen.queryByRole("list", { name: "Habits" })).toBeNull();
  });

  it("keeps the proposals when the suggestions fail to load", async () => {
    vi.mocked(api.listHabitSuggestions).mockRejectedValue(new Error("habits broke"));
    testRender(<Harness />);
    expect(await screen.findByText("habits broke")).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Proposals" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(await detailOf("deploy-skill")).toBeInTheDocument();
  });

  it("keeps the suggestions when the proposals fail to load", async () => {
    serveHabits([newHabit]);
    vi.mocked(api.listProposals).mockRejectedValue(new Error("proposals broke"));
    testRender(<Harness />);
    expect(await screen.findByText("proposals broke")).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Habits" })).toBeInTheDocument();
    expect(await detailOf("Skips the tests")).toBeInTheDocument();
  });

  it("moves through the suggestions with the arrow keys", async () => {
    serveHabits([newHabit, better]);
    const user = userEvent.setup();
    testRender(<Harness />);
    await detailOf("Skips the tests");
    screen.getByRole("link", { name: "Skips the tests" }).focus();
    await user.keyboard("{ArrowDown}");
    expect(await detailOf("Guesses instead of reading")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Guesses instead of reading" })).toHaveFocus();
    await user.keyboard("{ArrowUp}");
    expect(await detailOf("Skips the tests")).toBeInTheDocument();
  });
});
