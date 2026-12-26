import { notifications } from "@mantine/notifications";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { useRoute } from "../route";
import { makeDetail, makeMixedProposal, makeProposal } from "../testData";
import type { Proposal } from "../types";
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
}));

const first = makeProposal({ id: "p1", name: "deploy-skill.md" });
const second = makeProposal({ id: "p4", name: "second.md" });
const failed = makeProposal({ id: "p2", name: "broken.md", status: "failed", error: "push rejected" });
const applying = makeProposal({ id: "p3", name: "running.md", status: "applying" });

const Harness = (): JSX.Element => {
  const route = useRoute();
  return <InboxPage id={route.section === "inbox" ? route.id : null} />;
};

const serve = (proposals: readonly Proposal[]): void => {
  vi.mocked(api.listProposals).mockResolvedValue([...proposals]);
  vi.mocked(api.getProposal).mockImplementation((id) => {
    const found = proposals.find((proposal) => proposal.id === id);
    return Promise.resolve({ ...makeDetail({ id }), proposal: found ?? makeProposal({ id }) });
  });
};

const detailOf = async (name: string): Promise<HTMLElement> =>
  screen.findByRole("article", { name });

const narrowScreen = (): void => {
  const original = window.matchMedia.bind(window);
  vi.spyOn(window, "matchMedia").mockImplementation((query) =>
    Object.assign(original(query), { matches: query.includes("max-width: 56.25em") }),
  );
};

describe("InboxPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    window.location.hash = "#/inbox";
    vi.spyOn(notifications, "show").mockReturnValue("");
    serve([first, second, failed, applying]);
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
});
