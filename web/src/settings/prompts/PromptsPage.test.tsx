import { notifications } from "@mantine/notifications";
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makePrompt } from "../../testData";
import { testRender } from "../../ui/testRender";
import { PromptsPage } from "./PromptsPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  listPrompts: vi.fn(),
  getPrompt: vi.fn(),
  savePrompt: vi.fn(),
  resetPrompt: vi.fn(),
  getPromptHistory: vi.fn(),
}));

const editor = async (): Promise<HTMLElement> => screen.findByLabelText("Prompt content");

describe("PromptsPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(notifications, "show").mockReturnValue("id");
    vi.mocked(api.getPromptHistory).mockResolvedValue([]);
  });

  it("lists prompts by section with words, description and a changed mark", async () => {
    vi.mocked(api.listPrompts).mockResolvedValue([
      {
        name: "dream-plan",
        description: "Plans the dream.",
        section: "Dream",
        overridden: true,
        updated_at: "2026-11-03T10:00:00Z",
      },
      {
        name: "intake-judge",
        description: "Judges intake.",
        section: "Intake",
        overridden: false,
        updated_at: null,
      },
    ]);
    testRender(<PromptsPage name={null} />);
    expect(await screen.findByRole("link", { name: /Dream plan/ })).toHaveAttribute(
      "href",
      "#/settings/prompts/dream-plan",
    );
    expect(screen.getAllByRole("heading", { level: 3 }).map((node) => node.textContent)).toEqual([
      "Dream",
      "Intake",
    ]);
    expect(screen.getByText("Judges intake.")).toBeInTheDocument();
    expect(screen.getAllByText("Changed")).toHaveLength(1);
  });

  it("shows an empty list", async () => {
    vi.mocked(api.listPrompts).mockResolvedValue([]);
    testRender(<PromptsPage name={null} />);
    expect(await screen.findByText("No prompts")).toBeInTheDocument();
  });

  it("shows a list error", async () => {
    vi.mocked(api.listPrompts).mockRejectedValue(new Error("down"));
    testRender(<PromptsPage name={null} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  it("saves an edited prompt and reloads the history", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.savePrompt).mockResolvedValue(
      makePrompt({ content: "new text", overridden: true }),
    );
    testRender(<PromptsPage name="intake-judge" />);
    const input = await editor();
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
    testRender(<PromptsPage name="intake-judge" />);
    expect(await screen.findByRole("note")).toHaveTextContent(
      "This override was written for the old knowledge base layout. It mentions: paths:, /memory/. Review it or reset to the default.",
    );
  });

  it("shows no warning when there are none", async () => {
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptsPage name="intake-judge" />);
    await editor();
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("shows the API error on save and keeps the draft", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    vi.mocked(api.savePrompt).mockRejectedValue(new api.ApiError("too long", 422));
    testRender(<PromptsPage name="intake-judge" />);
    await user.type(await editor(), "x");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("too long");
    expect(await editor()).toHaveValue("default textx");
  });

  it("resets to default after a confirmation", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({ content: "custom", overridden: true }),
    );
    vi.mocked(api.resetPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptsPage name="intake-judge" />);
    await user.click(await screen.findByRole("button", { name: "Reset to default" }));
    expect(api.resetPrompt).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset to default" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Reset to default" }));
    expect(api.resetPrompt).toHaveBeenCalledWith("intake-judge");
    expect(await editor()).toHaveValue("default text");
  });

  it("shows the difference to the default", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({ content: "custom body", default: "the default body", overridden: true }),
    );
    testRender(<PromptsPage name="intake-judge" />);
    await user.click(await screen.findByRole("tab", { name: "Changes from default" }));
    const diff = screen.getByRole("region", { name: "Changes from the default" });
    expect(diff).toHaveTextContent("-the default body");
    expect(diff).toHaveTextContent("+custom body");
  });

  it("says when the text is the default", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(makePrompt());
    testRender(<PromptsPage name="intake-judge" />);
    await user.click(await screen.findByRole("tab", { name: "Changes from default" }));
    expect(screen.getByText("Same as the default.")).toBeInTheDocument();
  });

  it("lists the history and restores a version into the editor", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getPrompt).mockResolvedValue(
      makePrompt({ content: "custom", overridden: true }),
    );
    vi.mocked(api.getPromptHistory).mockResolvedValue([
      { content: null, deleted: true, created_at: "2026-11-04T10:00:00Z", created_by: "ui" },
      {
        content: "older body",
        deleted: false,
        created_at: "2026-11-03T10:00:00Z",
        created_by: "ui",
      },
    ]);
    testRender(<PromptsPage name="intake-judge" />);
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
    testRender(<PromptsPage name="intake-judge" />);
    await user.type(await editor(), "!");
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
    testRender(<PromptsPage name="intake-judge" />);
    expect(await screen.findByRole("alert")).toHaveTextContent("no prompt");
  });
});
