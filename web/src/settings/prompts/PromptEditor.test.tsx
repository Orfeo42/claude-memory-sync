import { notifications } from "@mantine/notifications";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makePrompt } from "../../testData";
import { testRender } from "../../ui/testRender";
import { endSession } from "../../ui/testSession";
import { PromptEditor } from "./PromptEditor";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getPrompt: vi.fn(),
  savePrompt: vi.fn(),
  resetPrompt: vi.fn(),
  getPromptHistory: vi.fn(),
}));

const editor = async (): Promise<HTMLElement> => screen.findByLabelText("Prompt content");

const openEditor = async (user: UserEvent): Promise<HTMLElement> => {
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  return editor();
};

describe("PromptEditor", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(notifications, "show").mockReturnValue("id");
    vi.mocked(api.getPromptHistory).mockResolvedValue([]);
  });

  it("saves an edited prompt and reloads the history", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.savePrompt).mockResolvedValue(
      makePrompt({ content: "new text", overridden: true }),
    );
    testRender(<PromptEditor name="intake-judge" />);
    const input = await openEditor(user);
    expect(screen.getByRole("heading", { name: "Intake judge" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Reset to default" })).toBeDisabled();
    await user.clear(input);
    await user.type(input, "new text");
    expect(screen.getByText("Unsaved changes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.savePrompt).toHaveBeenCalledWith("intake-judge", "new text");
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Prompt saved" }),
    );
    expect(api.getPromptHistory).toHaveBeenCalledTimes(2);
    expect(screen.queryByText("Unsaved changes")).not.toBeInTheDocument();
  });

  it("shows the legacy layout warning", async () => {
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({ overridden: true, warnings: ["paths:", "/memory/"] }),
    );
    testRender(<PromptEditor name="intake-judge" />);
    expect(await screen.findByRole("note")).toHaveTextContent(
      "This override was written for the old knowledge base layout. It mentions: paths:, /memory/. Review it or reset to the default.",
    );
  });

  it("shows no warning when there are none", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    await openEditor(user);
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("shows the API error on save and keeps the draft", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.savePrompt).mockRejectedValue(new api.ApiError("too long", 422));
    testRender(<PromptEditor name="intake-judge" />);
    await user.type(await openEditor(user), "x");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("too long");
    expect(await editor()).toHaveValue("default textx");
  });

  it("resets to default after a confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt({ content: "custom", overridden: true }));
    vi.mocked(api.resetPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    await user.click(await screen.findByRole("button", { name: "Reset to default" }));
    expect(api.resetPrompt).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset to default" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Reset to default" }));
    expect(api.resetPrompt).toHaveBeenCalledWith("intake-judge");
    expect(await openEditor(user)).toHaveValue("default text");
  });

  it("shows the difference to the default", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({
        content: "custom body",
        default: "the default body",
        overridden: true,
      }),
    );
    testRender(<PromptEditor name="intake-judge" />);
    await user.click(await screen.findByRole("tab", { name: "Changes from default" }));
    const diff = screen.getByRole("region", {
      name: "Changes from the default",
    });
    expect(diff).toHaveTextContent("-the default body");
    expect(diff).toHaveTextContent("+custom body");
  });

  it("says when the text is the default", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    await user.click(await screen.findByRole("tab", { name: "Changes from default" }));
    expect(screen.getByText("Same as the default.")).toBeInTheDocument();
  });

  it("lists the history and restores a version into the editor", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt({ content: "custom", overridden: true }));
    vi.mocked(api.getPromptHistory).mockResolvedValue([
      {
        content: null,
        deleted: true,
        created_at: "2026-11-04T10:00:00Z",
        created_by: "ui",
      },
      {
        content: "older body",
        deleted: false,
        created_at: "2026-11-03T10:00:00Z",
        created_by: "ui",
      },
    ]);
    testRender(<PromptEditor name="intake-judge" />);
    await user.click(await screen.findByRole("tab", { name: "History" }));
    const controls = screen.getAllByRole("button", { name: /by ui/ });
    expect(controls[0]).toHaveTextContent("Reset to default");
    expect(controls[1]).toHaveTextContent("Saved");
    await user.click(screen.getByRole("button", { name: /^Saved/ }));
    await user.click(await screen.findByRole("button", { name: "Restore into editor" }));
    expect(await editor()).toHaveValue("older body");
    expect(api.savePrompt).not.toHaveBeenCalled();
  });

  it("confirms a restore that would drop unsaved changes", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.getPromptHistory).mockResolvedValue([
      {
        content: "older body",
        deleted: false,
        created_at: "2026-11-03T10:00:00Z",
        created_by: "ui",
      },
    ]);
    testRender(<PromptEditor name="intake-judge" />);
    await user.type(await openEditor(user), "!");
    await user.click(screen.getByRole("tab", { name: "History" }));
    expect(screen.getByRole("tab", { name: "History" })).toHaveAttribute("aria-selected", "true");
    await user.click(screen.getByRole("button", { name: /^Saved/ }));
    await user.click(await screen.findByRole("button", { name: "Restore into editor" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Restore into editor" }));
    expect(await editor()).toHaveValue("older body");
  });

  it("shows a prompt load error", async () => {
    vi.mocked(api.getPrompt).mockRejectedValue(new Error("no prompt"));
    testRender(<PromptEditor name="intake-judge" />);
    expect(await screen.findByRole("alert")).toHaveTextContent("no prompt");
  });

  it("opens in Read with rendered Markdown and no text field", async () => {
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({ content: "# Judge\n\nRead **every** file." }),
    );
    testRender(<PromptEditor name="intake-judge" />);
    expect(await screen.findByRole("heading", { name: "Judge" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Read" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByText("every").tagName).toBe("STRONG");
    expect(screen.getByText("Judges intake.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Prompt content")).not.toBeInTheDocument();
  });

  it("opens the text field with the Edit button", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    expect(await openEditor(user)).toHaveValue("default text");
    expect(screen.getByRole("tab", { name: "Edit" })).toHaveAttribute("aria-selected", "true");
    expect(screen.queryByRole("button", { name: "Edit" })).not.toBeInTheDocument();
  });

  it("shows an unsaved draft in Read", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    await user.type(await openEditor(user), " changed");
    await user.click(screen.getByRole("tab", { name: "Read" }));
    expect(screen.getByText("default text changed")).toBeInTheDocument();
    expect(screen.getByText("Unsaved changes")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  it("goes back to Read after a save", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.savePrompt).mockResolvedValue(
      makePrompt({ content: "new text", overridden: true }),
    );
    testRender(<PromptEditor name="intake-judge" />);
    await user.type(await openEditor(user), "x");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("new text")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Read" })).toHaveAttribute("aria-selected", "true");
    expect(screen.queryByLabelText("Prompt content")).not.toBeInTheDocument();
  });

  it("keeps placeholder and marker text visible in Read", async () => {
    const content = [
      "Write to <target-path> now.",
      "",
      "===FILE: <target-path>===",
      "<full new file content>",
      "===END===",
      "",
      "<evidence>",
      "Keep this line.",
      "</evidence>",
      "",
      "<!-- marker comment -->",
    ].join("\n");
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt({ content }));
    testRender(<PromptEditor name="intake-judge" />);
    const panel = await screen.findByRole("tabpanel");
    for (const line of content.split("\n").filter((text) => text !== "")) {
      expect(panel).toHaveTextContent(line);
    }
  });

  it("links back to the flow of the prompt", async () => {
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt({ flow: "dream" }));
    testRender(<PromptEditor name="intake-judge" />);
    expect(screen.getByRole("link", { name: "Back to flows" })).toHaveAttribute(
      "href",
      "#/settings/flows",
    );
    expect(await screen.findByRole("link", { name: "Back to Dream" })).toHaveAttribute(
      "href",
      "#/settings/flows/dream",
    );
  });

  it("links back to all flows for a prompt without a flow", async () => {
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt({ flow: null }));
    testRender(<PromptEditor name="intake-judge" />);
    await screen.findByRole("tab", { name: "Read" });
    expect(screen.getByRole("link", { name: "Back to flows" })).toHaveAttribute(
      "href",
      "#/settings/flows",
    );
  });

  it("reopens the edit tab with the draft after the session ended", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptEditor name="intake-judge" />);
    await user.type(await openEditor(user), " changed");
    await endSession();
    cleanup();

    testRender(<PromptEditor name="intake-judge" />);
    expect(await editor()).toHaveValue("default text changed");
    expect(screen.getByRole("tab", { name: "Edit" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByText("Unsaved changes")).toBeInTheDocument();
    expect(api.savePrompt).not.toHaveBeenCalled();
    window.sessionStorage.clear();
  });
});
