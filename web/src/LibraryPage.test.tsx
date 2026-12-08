import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { LibraryPage } from "./LibraryPage";
import { makeChange, makeLibraryFile } from "./testData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getLibrary: vi.fn(),
  getLibraryFile: vi.fn(),
  chatLibraryFile: vi.fn(),
  reviseLibraryFile: vi.fn(),
  saveLibraryFile: vi.fn(),
}));

const PATH = "global/rules/go.md";

describe("LibraryPage list", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getLibrary).mockResolvedValue({
      always_loaded_bytes: 2048,
      files: [
        makeLibraryFile({ pending_proposal: true }),
        makeLibraryFile({
          path: "global/rules/ts.md",
          name: "ts.md",
          scope: "paths",
          paths: ["**/*.ts"],
        }),
        makeLibraryFile({
          path: "global/skills/deploy/SKILL.md",
          kind: "skill",
          name: "deploy",
          scope: "on-demand",
          uses: 4,
        }),
        makeLibraryFile({
          path: "global/agents/a.md",
          kind: "agent",
          name: "a.md",
          scope: "on-demand",
        }),
      ],
    });
  });

  it("shows the summary and groups files by scope", async () => {
    render(<LibraryPage path={null} />);
    expect(
      await screen.findByText(/Always loaded: 2\.0 KiB in 1 files/),
    ).toBeInTheDocument();
    const always = screen.getByRole("region", { name: "Always loaded" });
    expect(within(always).getByRole("link", { name: "go.md" })).toHaveAttribute(
      "href",
      `#/library/${encodeURIComponent(PATH)}`,
    );
    expect(within(always).getByText("review pending")).toBeInTheDocument();
    const byType = screen.getByRole("region", { name: "Loaded by file type" });
    expect(within(byType).getByText("ts.md")).toBeInTheDocument();
    expect(within(byType).getByText("**/*.ts")).toBeInTheDocument();
    const onDemand = screen.getByRole("region", { name: "On demand" });
    expect(within(onDemand).getByText("4 uses, 30 days")).toBeInTheDocument();
    expect(within(onDemand).getByText("agent")).toBeInTheDocument();
    expect(within(onDemand).queryByText("ts.md")).toBeNull();
  });

  it("shows a load error", async () => {
    vi.mocked(api.getLibrary).mockRejectedValue(new Error("down"));
    render(<LibraryPage path={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });
});

describe("LibraryPage file view", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getLibraryFile).mockResolvedValue({
      path: PATH,
      content: "# Go rules\n\nUse gofumpt.",
      sha256: "sha-1",
    });
  });

  it("loads the file and renders its content", async () => {
    render(<LibraryPage path={PATH} />);
    expect(
      await screen.findByRole("heading", { name: PATH }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Use gofumpt.")).toBeInTheDocument();
    expect(api.getLibraryFile).toHaveBeenCalledWith(PATH, expect.any(AbortSignal));
    expect(screen.getByRole("link", { name: "Back to Library" })).toHaveAttribute(
      "href",
      "#/library",
    );
    expect(screen.getByRole("button", { name: "Draft revision" })).toBeDisabled();
  });

  it("chats, drafts a revision and saves it", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
    vi.mocked(api.reviseLibraryFile).mockResolvedValue({
      content: "new text",
      base_sha256: "sha-1",
      diff: "-old\n+new",
    });
    vi.mocked(api.saveLibraryFile).mockResolvedValue(makeChange());
    render(<LibraryPage path={PATH} />);
    await screen.findByText("Use gofumpt.");
    await user.type(screen.getByLabelText("Message"), "shorten it");
    await user.click(screen.getByRole("button", { name: "Send" }));
    expect(api.chatLibraryFile).toHaveBeenCalledWith(PATH, "shorten it", "sonnet", []);
    expect(await screen.findByText("Sure.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Draft revision" }));
    expect(api.reviseLibraryFile).toHaveBeenCalledWith(PATH, "sonnet", [
      { role: "user", content: "shorten it" },
      { role: "assistant", content: "Sure." },
    ]);
    expect(await screen.findByText(/\+new/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save this version" }));
    expect(api.saveLibraryFile).toHaveBeenCalledWith(PATH, "new text", "sha-1");
    expect(await screen.findByRole("status")).toHaveTextContent("Saved");
    expect(screen.getByRole("link", { name: "See it in Changes" })).toHaveAttribute(
      "href",
      "#/changes",
    );
    expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("button", { name: "Save this version" })).toBeNull();
  });

  it("discards a draft", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
    vi.mocked(api.reviseLibraryFile).mockResolvedValue({
      content: "new text",
      base_sha256: "sha-1",
      diff: "-old\n+new",
    });
    render(<LibraryPage path={PATH} />);
    await screen.findByText("Use gofumpt.");
    await user.type(screen.getByLabelText("Message"), "x");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("Sure.");
    await user.click(screen.getByRole("button", { name: "Draft revision" }));
    await user.click(await screen.findByRole("button", { name: "Discard" }));
    expect(screen.queryByText(/\+new/)).toBeNull();
    expect(api.saveLibraryFile).not.toHaveBeenCalled();
  });

  it("offers a reload on a conflict", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
    vi.mocked(api.reviseLibraryFile).mockResolvedValue({
      content: "new text",
      base_sha256: "sha-1",
      diff: "-old\n+new",
    });
    vi.mocked(api.saveLibraryFile).mockRejectedValue(
      new api.ApiError("file changed since it was loaded", 409),
    );
    render(<LibraryPage path={PATH} />);
    await screen.findByText("Use gofumpt.");
    await user.type(screen.getByLabelText("Message"), "x");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("Sure.");
    await user.click(screen.getByRole("button", { name: "Draft revision" }));
    await user.click(await screen.findByRole("button", { name: "Save this version" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "file changed since it was loaded",
    );
    await user.click(screen.getByRole("button", { name: "Reload file" }));
    expect(api.getLibraryFile).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("button", { name: "Reload file" })).toBeNull();
  });

  it("shows a validation error without a reload button", async () => {
    const user = userEvent.setup();
    vi.mocked(api.chatLibraryFile).mockResolvedValue("Sure.");
    vi.mocked(api.reviseLibraryFile).mockResolvedValue({
      content: "new text",
      base_sha256: "sha-1",
      diff: "-old\n+new",
    });
    vi.mocked(api.saveLibraryFile).mockRejectedValue(
      new api.ApiError("frontmatter is invalid", 422),
    );
    render(<LibraryPage path={PATH} />);
    await screen.findByText("Use gofumpt.");
    await user.type(screen.getByLabelText("Message"), "x");
    await user.click(screen.getByRole("button", { name: "Send" }));
    await screen.findByText("Sure.");
    await user.click(screen.getByRole("button", { name: "Draft revision" }));
    await user.click(await screen.findByRole("button", { name: "Save this version" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("frontmatter is invalid");
    expect(screen.queryByRole("button", { name: "Reload file" })).toBeNull();
  });
});
