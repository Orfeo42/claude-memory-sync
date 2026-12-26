import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { notifications } from "@mantine/notifications";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { useRoute } from "../../route";
import { makeChange, makeLibraryFile } from "../../testData";
import type { GraphNode, NodeDetail } from "../../types";
import { testRender } from "../../ui/testRender";
import { endSession } from "../../ui/testSession";
import { FilesPage } from "./FilesPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  searchGraph: vi.fn(),
  getGraphNode: vi.fn(),
  getLibrary: vi.fn(),
  getLibraryFile: vi.fn(),
  chatLibraryFile: vi.fn(),
  reviseLibraryFile: vi.fn(),
  saveLibraryFile: vi.fn(),
}));

vi.mock("@mantine/notifications", () => ({ notifications: { show: vi.fn() } }));

const PATH = "knowledge/rules/go.md";
const CONTENT = "---\napplies_to:\n  - \"**/*.go\"\n---\n# Go rules\n\nUse gofumpt.\n";

const node: GraphNode = {
  id: PATH,
  kind: "rule",
  project: "",
  name: "go",
  type: "",
  description: "Go style",
  bytes: 90,
  lines: 7,
  last_commit: 1_700_000_000,
  scoped: true,
  in_degree: 1,
  out_degree: 1,
  connections: 2,
  broken_links: 1,
  orphan: false,
  promotion_candidate: false,
  uses: 0,
  topics: ["golang"],
  topic_ids: ["knowledge/topics/golang.md"],
  parent_id: "",
  depth: -1,
  total: 0,
  children: 0,
};

const detail = (overrides: Partial<NodeDetail> = {}): NodeDetail => ({
  node,
  content: CONTENT,
  links_out: [{ id: "knowledge/rules/sql.md", name: "sql", kind: "rule", project: "", edge_kind: "link", provenance: "extracted" }],
  links_in: [],
  broken: ["nowhere"],
  ...overrides,
});

const open = (): void => {
  testRender(<FilesPage path={PATH} />);
};

const Routed = (): JSX.Element => {
  const route = useRoute();
  return route.section === "knowledge" && route.page === "files" ? (
    <FilesPage path={route.path} />
  ) : (
    <p>elsewhere</p>
  );
};

const draftRevision = async (): Promise<ReturnType<typeof userEvent.setup>> => {
  const user = userEvent.setup();
  vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
  vi.mocked(api.reviseLibraryFile).mockResolvedValue({
    content: "new text",
    base_sha256: "sha-1",
    diff: "@@ -1 +1 @@\n-old\n+new",
  });
  open();
  await user.click(await screen.findByRole("tab", { name: "Improve with chat" }));
  await user.type(screen.getByRole("textbox", { name: "Message" }), "shorten it");
  await user.click(screen.getByRole("button", { name: "Send" }));
  await screen.findByText("Sure.");
  await user.click(screen.getByRole("button", { name: "Draft revision" }));
  await screen.findByRole("region", { name: "Proposed revision" });
  return user;
};

describe("FilesPage file view", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    window.sessionStorage.clear();
    vi.mocked(api.searchGraph).mockResolvedValue({ total: 0, projects: [], nodes: [] });
    vi.mocked(api.getLibraryFile).mockResolvedValue({ path: PATH, content: CONTENT, sha256: "sha-1", siblings: [] });
    vi.mocked(api.getGraphNode).mockResolvedValue(detail());
    vi.mocked(api.getLibrary).mockResolvedValue({
      always_loaded_bytes: 0,
      files: [makeLibraryFile({ path: PATH, scope: "paths", paths: ["**/*.go"], pending_proposal: true })],
    });
  });

  it("shows the header, the content and the links", async () => {
    open();
    expect(await screen.findByRole("heading", { name: "go" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Go rules" })).toBeInTheDocument();
    expect(await screen.findByText("Loaded for files matching")).toBeInTheDocument();
    expect(screen.getByText("**/*.go")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Review pending" })).toHaveAttribute("href", "#/inbox");
    expect(screen.getByRole("link", { name: "Show in network" })).toHaveAttribute(
      "href",
      `#/knowledge/network/${encodeURIComponent(PATH)}`,
    );
    expect(screen.getByRole("link", { name: "Back to files" })).toHaveAttribute("href", "#/knowledge/files");
    expect(screen.getByRole("link", { name: "sql" })).toHaveAttribute(
      "href",
      `#/knowledge/files/${encodeURIComponent("knowledge/rules/sql.md")}`,
    );
    expect(screen.getByRole("link", { name: "golang" })).toBeInTheDocument();
    expect(screen.getByText("nowhere")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Frontmatter" })).toBeInTheDocument();
  });

  it("switches to the raw text", async () => {
    const user = userEvent.setup();
    open();
    await user.click(await screen.findByRole("radio", { name: "Raw" }));
    expect(screen.getByText(/applies_to/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Go rules" })).toBeNull();
  });

  it("opens a skill side file that is not in the graph and lists its siblings", async () => {
    const side = "knowledge/skills/x/bin/run";
    const skill = "knowledge/skills/x/skill.md";
    vi.mocked(api.getLibraryFile).mockResolvedValue({ path: side, content: "#!/bin/sh", sha256: "s", siblings: [skill] });
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("no node", 404));
    testRender(<FilesPage path={side} />);
    expect(await screen.findByRole("heading", { name: "run" })).toBeInTheDocument();
    expect(screen.getByText("#!/bin/sh")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "skill.md" })).toHaveAttribute(
      "href",
      `#/knowledge/files/${encodeURIComponent(skill)}`,
    );
    expect(screen.queryByRole("link", { name: "Show in network" })).toBeNull();
  });

  it("shows a topic read only", async () => {
    vi.mocked(api.getLibraryFile).mockRejectedValue(new api.ApiError("not allowed", 422));
    open();
    expect(await screen.findByRole("heading", { name: "Go rules" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("tab", { name: "Improve with chat" })).toBeNull();
  });

  it("shows an error when the file does not exist", async () => {
    vi.mocked(api.getLibraryFile).mockRejectedValue(new api.ApiError("x", 404));
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("x", 404));
    open();
    expect(await screen.findByRole("alert")).toHaveTextContent("This file was not found.");
  });

  it("shows a load error", async () => {
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("down", 502));
    open();
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("previews an edit and saves it with the base hash and reason", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveLibraryFile).mockResolvedValue(makeChange());
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    expect(screen.getByRole("button", { name: "Preview changes" })).toBeDisabled();
    await user.type(screen.getByRole("textbox", { name: "Content" }), "More.");
    await user.type(screen.getByRole("textbox", { name: "Reason (optional)" }), "add more");
    await user.click(screen.getByRole("button", { name: "Preview changes" }));
    const diff = screen.getByRole("region", { name: "Your changes" });
    expect(within(diff).getByText(/\+More\./)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveLibraryFile).toHaveBeenCalledWith(PATH, `${CONTENT}More.`, "sha-1", "add more");
    await waitFor(() => {
      expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
    });
    expect(notifications.show).toHaveBeenCalledWith(expect.objectContaining({ title: "Saved" }));
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
  });

  it("asks before Cancel drops an unsaved edit", async () => {
    const user = userEvent.setup();
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Keep editing" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("textbox", { name: "Content" })).toHaveValue(`${CONTENT}x`);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Discard edit" }));
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes an untouched editor without asking", async () => {
    const user = userEvent.setup();
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
  });

  it.each(["Back to files", "sql", "golang", "Show in network"])(
    "asks before the link %s drops an unsaved edit",
    async (name) => {
      const user = userEvent.setup();
      const start = `#/knowledge/files/${encodeURIComponent(PATH)}`;
      window.location.hash = start;
      testRender(<Routed />);
      await user.click(await screen.findByRole("button", { name: "Edit" }));
      await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
      const link = screen.getByRole("link", { name });
      const target = link.getAttribute("href");
      await user.click(link);
      await user.click(await screen.findByRole("button", { name: "Discard edit" }));
      await waitFor(() => {
        expect(window.location.hash).toBe(target);
      });
    },
  );

  it("offers to show more of a long description", async () => {
    const original = window.ResizeObserver;
    window.ResizeObserver = class {
      private readonly callback: ResizeObserverCallback;

      constructor(callback: ResizeObserverCallback) {
        this.callback = callback;
      }

      observe(target: Element): void {
        const contentRect = { x: 0, y: 0, width: 600, height: 200, top: 0, left: 0, right: 600, bottom: 200 };
        const size = [{ inlineSize: 600, blockSize: 200 }];
        this.callback(
          [
            {
              target,
              contentRect: { ...contentRect, toJSON: () => contentRect },
              borderBoxSize: size,
              contentBoxSize: size,
              devicePixelContentBoxSize: size,
            },
          ],
          this,
        );
      }

      unobserve(): void {
        return;
      }

      disconnect(): void {
        return;
      }
    };
    const user = userEvent.setup();
    open();
    const more = await screen.findByRole("button", { name: "Show more" });
    await user.click(more);
    expect(screen.getByRole("button", { name: "Show less" })).toHaveAttribute("aria-expanded", "true");
    window.ResizeObserver = original;
  });

  it("keeps the edit on a conflict and offers to reload", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveLibraryFile).mockRejectedValue(new api.ApiError("file changed since it was loaded", 409));
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
    await user.click(screen.getByRole("button", { name: "Preview changes" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("The file changed since you opened it");
    await user.click(screen.getByRole("button", { name: "Discard my edit and reload" }));
    expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
  });

  it("shows a validation error on save without a reload button", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveLibraryFile).mockRejectedValue(new api.ApiError("frontmatter is invalid", 422));
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
    await user.click(screen.getByRole("button", { name: "Preview changes" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("frontmatter is invalid");
    expect(screen.queryByRole("button", { name: "Discard my edit and reload" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Back to editing" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Discard edit" }));
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
  });

  it("chats, drafts a revision and saves it", async () => {
    vi.mocked(api.saveLibraryFile).mockResolvedValue(makeChange());
    const user = await draftRevision();
    expect(api.chatLibraryFile).toHaveBeenCalledWith(PATH, "shorten it", "sonnet", []);
    expect(api.reviseLibraryFile).toHaveBeenCalledWith(PATH, "sonnet", [
      { role: "user", content: "shorten it" },
      { role: "assistant", content: "Sure." },
    ]);
    await user.click(screen.getByRole("button", { name: "Save this version" }));
    expect(api.saveLibraryFile).toHaveBeenCalledWith(PATH, "new text", "sha-1");
    await waitFor(() => {
      expect(screen.queryByRole("region", { name: "Proposed revision" })).toBeNull();
    });
    expect(notifications.show).toHaveBeenCalled();
    expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
  });

  it("discards a draft", async () => {
    const user = await draftRevision();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.queryByRole("region", { name: "Proposed revision" })).toBeNull();
    expect(api.saveLibraryFile).not.toHaveBeenCalled();
  });

  it("offers a reload when saving a draft conflicts", async () => {
    vi.mocked(api.saveLibraryFile).mockRejectedValue(new api.ApiError("changed", 409));
    const user = await draftRevision();
    await user.click(screen.getByRole("button", { name: "Save this version" }));
    await user.click(await screen.findByRole("button", { name: "Reload file" }));
    expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("button", { name: "Reload file" })).toBeNull();
  });

  it("brings back the edit and the chat after the session ended, against the version they started from", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
    vi.mocked(api.saveLibraryFile).mockRejectedValue(new api.ApiError("file changed since it was loaded", 409));
    vi.mocked(api.reviseLibraryFile).mockResolvedValue({
      content: "new text",
      base_sha256: "sha-1",
      diff: "@@ -1 +1 @@\n-old\n+new",
    });
    open();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    await user.type(screen.getByRole("textbox", { name: "Content" }), "More.");
    await user.type(screen.getByRole("textbox", { name: "Reason (optional)" }), "add more");
    await user.click(screen.getByRole("tab", { name: "Improve with chat" }));
    await user.selectOptions(screen.getByLabelText("Model"), "opus");
    await user.type(screen.getByRole("textbox", { name: "Message" }), "shorten it{Enter}");
    await screen.findByText("Sure.");
    await user.click(screen.getByRole("button", { name: "Draft revision" }));
    await screen.findByRole("region", { name: "Proposed revision" });
    vi.mocked(api.chatLibraryFile).mockReturnValue(new Promise<string>(() => undefined));
    await user.type(screen.getByRole("textbox", { name: "Message" }), "unanswered{Enter}");
    await endSession();
    cleanup();

    vi.mocked(api.getLibraryFile).mockResolvedValue({ path: PATH, content: "other\n", sha256: "sha-2", siblings: [] });
    open();
    expect(await screen.findByRole("textbox", { name: "Content" })).toHaveValue(`${CONTENT}More.`);
    expect(screen.getByRole("textbox", { name: "Reason (optional)" })).toHaveValue("add more");
    await user.click(screen.getByRole("button", { name: "Preview changes" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveLibraryFile).toHaveBeenCalledWith(PATH, `${CONTENT}More.`, "sha-1", "add more");
    expect(await screen.findByRole("alert")).toHaveTextContent("The file changed since you opened it");
    await user.click(screen.getByRole("tab", { name: "Improve with chat" }));
    expect(screen.getByText("Sure.")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("unanswered");
    expect(screen.queryByText("unanswered", { selector: "p" })).toBeNull();
    expect(screen.getByLabelText("Model")).toHaveValue("opus");
    await user.click(screen.getByRole("button", { name: "Save this version" }));
    expect(api.saveLibraryFile).toHaveBeenLastCalledWith(PATH, "new text", "sha-1");
    expect(window.sessionStorage.getItem(`session:draft:/ file:${PATH}`)).toBeNull();
    expect(window.sessionStorage.getItem(`session:draft:/ chat:${PATH}`)).toBeNull();
  });

  it("drops stored drafts of the wrong shape", async () => {
    window.sessionStorage.setItem(`session:draft:/ file:${PATH}`, JSON.stringify({ base: { path: PATH }, text: "x" }));
    window.sessionStorage.setItem(`session:draft:/ chat:${PATH}`, JSON.stringify({ chat: [{ id: "1" }], model: "opus", draft: "x" }));
    open();
    expect(await screen.findByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
    await userEvent.click(screen.getByRole("tab", { name: "Improve with chat" }));
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("");
    expect(window.sessionStorage.getItem(`session:draft:/ file:${PATH}`)).toBeNull();
    expect(window.sessionStorage.getItem(`session:draft:/ chat:${PATH}`)).toBeNull();
  });

  it.each([404, 422])("shows the content of a node without a file (%s) despite a stored chat", async (status) => {
    window.sessionStorage.setItem(
      `session:draft:/ chat:${PATH}`,
      JSON.stringify({ chat: [], model: "sonnet", draft: "shorter", revision: null }),
    );
    vi.mocked(api.getLibraryFile).mockRejectedValue(new api.ApiError("no file", status));
    open();
    expect(await screen.findByRole("heading", { name: "Go rules" })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: "Improve with chat" })).toBeNull();
  });
});
