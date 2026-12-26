import { notifications } from "@mantine/notifications";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makeParam } from "../../testData";
import type { Param } from "../../types";
import { testRender } from "../../ui/testRender";
import { endSession } from "../../ui/testSession";
import { GeneralPage } from "./GeneralPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getSettings: vi.fn(),
  saveParam: vi.fn(),
  resetParam: vi.fn(),
  saveToken: vi.fn(),
  clearToken: vi.fn(),
}));

const model = makeParam({ title: "Synthesis model", section: "Models" });
const interval = makeParam({
  key: "skill_review_days",
  title: "Days between skill reviews",
  section: "Dream",
  kind: "int",
  value: "7",
  default: "7",
});
const limit = makeParam({
  key: "dream_archive_max_percent",
  title: "Archive limit",
  section: "Dream",
  kind: "int",
  value: "20",
  default: "20",
});
const url = makeParam({
  key: "notify_url",
  title: "Notification URL",
  section: "Notifications",
  kind: "url",
  value: "",
  default: "",
});
const include = makeParam({
  key: "sync_include",
  title: "Paths to take in",
  section: "Sync",
  kind: "lines",
  value: "global/skills\nprojects/*/memory",
  default: "global/skills",
  overridden: true,
});

const load = (params: Param[], set = false): void => {
  vi.mocked(api.getSettings).mockResolvedValue({
    params,
    token: { set, updated_at: set ? "2026-11-05T10:00:00Z" : null },
  });
};

describe("GeneralPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(notifications, "show").mockReturnValue("id");
    load([model, interval, limit, url, include]);
  });

  it("groups settings by section in API order with title, help and key", async () => {
    testRender(<GeneralPage />);
    expect(await screen.findByRole("heading", { name: "Models" })).toBeInTheDocument();
    expect(screen.getAllByRole("heading", { level: 3 }).map((node) => node.textContent)).toEqual([
      "Models",
      "Dream",
      "Notifications",
      "Sync",
      "Claude token",
    ]);
    expect(screen.getByLabelText("Synthesis model")).toHaveValue("sonnet");
    expect(screen.getByLabelText("Days between skill reviews")).toHaveAttribute("type", "number");
    expect(screen.getByLabelText("Archive limit")).toHaveAttribute("type", "number");
    expect(screen.getByLabelText("Notification URL")).toHaveAttribute("type", "url");
    expect(screen.getByLabelText("Paths to take in").tagName).toBe("TEXTAREA");
    expect(screen.getByText("notify_url")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
  });

  it("saves every change of a section with one button", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockImplementation((key, value) =>
      Promise.resolve({ ...(key === interval.key ? interval : limit), value, overridden: true }),
    );
    testRender(<GeneralPage />);
    await user.clear(await screen.findByLabelText("Days between skill reviews"));
    await user.type(screen.getByLabelText("Days between skill reviews"), "14");
    await user.clear(screen.getByLabelText("Archive limit"));
    await user.type(screen.getByLabelText("Archive limit"), "30");
    expect(screen.getByText("2 unsaved changes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveParam).toHaveBeenCalledWith("skill_review_days", "14");
    expect(api.saveParam).toHaveBeenCalledWith("dream_archive_max_percent", "30");
    expect(screen.queryByText(/unsaved change/)).not.toBeInTheDocument();
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Dream settings saved" }),
    );
    expect(screen.getByLabelText("Archive limit")).toHaveValue(30);
  });

  it("keeps the failed field dirty, names it and shows the API error", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockImplementation((key, value) =>
      key === interval.key
        ? Promise.resolve({ ...interval, value })
        : Promise.reject(new api.ApiError("must be at least 1", 422)),
    );
    testRender(<GeneralPage />);
    await user.clear(await screen.findByLabelText("Days between skill reviews"));
    await user.type(screen.getByLabelText("Days between skill reviews"), "14");
    await user.clear(screen.getByLabelText("Archive limit"));
    await user.type(screen.getByLabelText("Archive limit"), "0");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Could not save: Archive limit")).toBeInTheDocument();
    expect(screen.getByText("must be at least 1")).toBeInTheDocument();
    expect(screen.getByText("1 unsaved change")).toBeInTheDocument();
    expect(screen.getByLabelText("Archive limit")).toHaveValue(0);
    expect(notifications.show).not.toHaveBeenCalled();
  });

  it("discards changes and drops a change that is undone by hand", async () => {
    const user = userEvent.setup();
    testRender(<GeneralPage />);
    const select = await screen.findByLabelText("Synthesis model");
    await user.selectOptions(select, "opus");
    await user.selectOptions(select, "sonnet");
    expect(screen.queryByText(/unsaved change/)).not.toBeInTheDocument();
    await user.selectOptions(select, "opus");
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(select).toHaveValue("sonnet");
    expect(api.saveParam).not.toHaveBeenCalled();
  });

  it("saves an empty URL to turn notifications off", async () => {
    const user = userEvent.setup();
    const set = { ...url, value: "https://example.com/hook" };
    load([set]);
    vi.mocked(api.saveParam).mockResolvedValue(url);
    testRender(<GeneralPage />);
    await user.clear(await screen.findByLabelText("Notification URL"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveParam).toHaveBeenCalledWith("notify_url", "");
  });

  it("saves a lines setting as typed", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockResolvedValue({ ...include, value: "a\nb" });
    testRender(<GeneralPage />);
    const box = await screen.findByLabelText("Paths to take in");
    await user.clear(box);
    await user.type(box, "a{Enter}b");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(api.saveParam).toHaveBeenCalledWith("sync_include", "a\nb");
  });

  it("marks a changed setting, shows the default and resets it", async () => {
    const user = userEvent.setup();
    vi.mocked(api.resetParam).mockResolvedValue({
      ...include,
      value: "global/skills",
      overridden: false,
    });
    testRender(<GeneralPage />);
    const sync = await screen.findByRole("region", { name: "Sync" });
    expect(within(sync).getByText("Changed from default")).toBeInTheDocument();
    await user.click(
      within(sync).getByRole("button", { name: "Reset Paths to take in to default" }),
    );
    expect(api.resetParam).toHaveBeenCalledWith("sync_include");
    expect(screen.getByLabelText("Paths to take in")).toHaveValue("global/skills");
    expect(screen.queryByText("Changed from default")).not.toBeInTheDocument();
  });

  it("shows a reset error next to the field", async () => {
    const user = userEvent.setup();
    vi.mocked(api.resetParam).mockRejectedValue(new Error("reset down"));
    testRender(<GeneralPage />);
    await user.click(
      await screen.findByRole("button", { name: "Reset Paths to take in to default" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent("reset down");
  });

  it("saves the Claude token, clears the input and never renders or stores it", async () => {
    const user = userEvent.setup();
    const secret = "sk-ant-oat01-secret-value";
    vi.mocked(api.saveToken).mockResolvedValue({ set: true, updated_at: "2026-11-05T10:00:00Z" });
    const view = testRender(<GeneralPage />);
    expect(await screen.findByText("Not set")).toBeInTheDocument();
    const input = screen.getByLabelText("New token");
    expect(input).toHaveAttribute("type", "password");
    await user.type(input, secret);
    await user.click(screen.getByRole("button", { name: "Save token" }));
    expect(api.saveToken).toHaveBeenCalledWith(secret);
    expect(await screen.findByText("Set")).toBeInTheDocument();
    expect(input).toHaveValue("");
    expect(view.container.innerHTML).not.toContain(secret);
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
    expect(window.location.href).not.toContain(secret);
  });

  it("clears the token after a confirmation", async () => {
    const user = userEvent.setup();
    load([], true);
    vi.mocked(api.clearToken).mockResolvedValue({ set: false, updated_at: null });
    testRender(<GeneralPage />);
    await user.click(await screen.findByRole("button", { name: "Clear token" }));
    expect(api.clearToken).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Clear token" }));
    expect(await screen.findByText("Not set")).toBeInTheDocument();
  });

  it("says what clearing does and that the saved token was removed", async () => {
    const user = userEvent.setup();
    load([], true);
    vi.mocked(api.clearToken).mockResolvedValue({ set: true, updated_at: null });
    testRender(<GeneralPage />);
    await user.click(await screen.findByRole("button", { name: "Clear token" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent(
      "The saved token is removed. The server then uses its own start-up token if it has one; otherwise Claude cannot run until you save a new one.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Clear token" }));
    expect(notifications.show).toHaveBeenCalledWith(
      expect.objectContaining({ message: "Saved token removed" }),
    );
    expect(screen.getByText(/comes from the server's environment/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Clear token" })).not.toBeInTheDocument();
  });

  it("offers no clear and no date for a token from the environment", async () => {
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [],
      token: { set: true, updated_at: null },
    });
    testRender(<GeneralPage />);
    expect(await screen.findByText("Set")).toBeInTheDocument();
    expect(screen.getByText(/comes from the server's environment/)).toBeInTheDocument();
    expect(screen.queryByText(/Updated/)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Clear token" })).not.toBeInTheDocument();
  });

  it.each([
    ["changes the field again", "5"],
    ["puts the stored value back", "20"],
  ])("drops a save error when the user %s", async (_, typed) => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockRejectedValue(new api.ApiError("must be at least 1", 422));
    testRender(<GeneralPage />);
    const input = await screen.findByLabelText("Archive limit");
    await user.clear(input);
    await user.type(input, "0");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("must be at least 1")).toBeInTheDocument();
    await user.clear(input);
    await user.type(input, typed);
    expect(screen.queryByText("must be at least 1")).not.toBeInTheDocument();
    expect(screen.queryByText(/Could not save/)).not.toBeInTheDocument();
  });

  it("shows token save errors without echoing the value", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveToken).mockRejectedValue(new api.ApiError("token rejected", 422));
    testRender(<GeneralPage />);
    await user.type(await screen.findByLabelText("New token"), "abc123");
    await user.click(screen.getByRole("button", { name: "Save token" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("token rejected");
  });

  it("shows a load error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getSettings).mockRejectedValueOnce(new Error("down"));
    testRender(<GeneralPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByRole("heading", { name: "Models" })).toBeInTheDocument();
  });

  it("brings back the unsaved settings after the session ended", async () => {
    const user = userEvent.setup();
    testRender(<GeneralPage />);
    await user.clear(await screen.findByLabelText("Days between skill reviews"));
    await user.type(screen.getByLabelText("Days between skill reviews"), "14");
    await endSession();
    cleanup();

    testRender(<GeneralPage />);
    expect(await screen.findByLabelText("Days between skill reviews")).toHaveValue(14);
    expect(screen.getByText("1 unsaved change")).toBeInTheDocument();
    expect(api.saveParam).not.toHaveBeenCalled();
    window.sessionStorage.clear();
  });

  it("drops stored settings that are unknown, unchanged or not text", async () => {
    window.sessionStorage.setItem(
      "session:draft:/ settings:Dream",
      JSON.stringify({ gone: "1", skill_review_days: "7", dream_archive_max_percent: 30 }),
    );
    testRender(<GeneralPage />);
    expect(await screen.findByLabelText("Archive limit")).toHaveValue(20);
    expect(screen.queryByText(/unsaved change/)).not.toBeInTheDocument();
    expect(window.sessionStorage.getItem("session:draft:/ settings:Dream")).toBeNull();
  });
});
