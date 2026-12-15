import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { SettingsPage } from "./SettingsPage";
import { makeParam, makeSyncMachine } from "./testData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getSettings: vi.fn(),
  getSyncMachines: vi.fn(),
  saveParam: vi.fn(),
  resetParam: vi.fn(),
  saveToken: vi.fn(),
  clearToken: vi.fn(),
}));

describe("SettingsPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getSyncMachines).mockResolvedValue({
      server: { include: [], exclude: [] },
      machines: [],
    });
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [
        makeParam(),
        makeParam({
          key: "staleness_enabled",
          kind: "bool",
          value: "false",
          default: "false",
        }),
        makeParam({
          key: "dream_archive_max_percent",
          kind: "int",
          value: "20",
          default: "20",
        }),
        makeParam({
          key: "notify_url",
          kind: "url",
          value: "",
          default: "",
          overridden: false,
        }),
      ],
      token: { set: false, updated_at: null },
    });
  });

  it("saves a model param", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockResolvedValue(
      makeParam({ value: "opus", overridden: true }),
    );
    render(<SettingsPage />);
    await user.selectOptions(await screen.findByLabelText("synth_model"), "opus");
    await user.click(screen.getByRole("button", { name: "Save synth_model" }));
    expect(api.saveParam).toHaveBeenCalledWith("synth_model", "opus");
    expect(await screen.findByText("overridden")).toBeInTheDocument();
  });

  it("saves a bool param as a string", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockResolvedValue(
      makeParam({ key: "staleness_enabled", kind: "bool", value: "true", overridden: true }),
    );
    render(<SettingsPage />);
    await user.click(await screen.findByLabelText("staleness_enabled"));
    await user.click(screen.getByRole("button", { name: "Save staleness_enabled" }));
    expect(api.saveParam).toHaveBeenCalledWith("staleness_enabled", "true");
  });

  it("renders knowledge_pages as a checkbox and reports the saved value", async () => {
    const user = userEvent.setup();
    const saved = makeParam({
      key: "knowledge_pages",
      kind: "bool",
      value: "true",
      default: "false",
      overridden: true,
    });
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [
        makeParam({
          key: "knowledge_pages",
          kind: "bool",
          value: "false",
          default: "false",
        }),
      ],
      token: { set: false, updated_at: null },
    });
    vi.mocked(api.saveParam).mockResolvedValue(saved);
    const onParamSaved = vi.fn();
    render(<SettingsPage onParamSaved={onParamSaved} />);
    const box = await screen.findByLabelText("knowledge_pages");
    expect(box).toHaveAttribute("type", "checkbox");
    await user.click(box);
    await user.click(screen.getByRole("button", { name: "Save knowledge_pages" }));
    expect(api.saveParam).toHaveBeenCalledWith("knowledge_pages", "true");
    expect(onParamSaved).toHaveBeenCalledWith(saved);
  });

  it("shows an inline validation error for an int param", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockRejectedValue(
      new api.ApiError("dream_archive_max_percent must be at least 1", 422),
    );
    render(<SettingsPage />);
    const input = await screen.findByLabelText("dream_archive_max_percent");
    await user.clear(input);
    await user.type(input, "5");
    await user.click(screen.getByRole("button", { name: "Save dream_archive_max_percent" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "dream_archive_max_percent must be at least 1",
    );
  });

  it("renders a url param as a url input and saves it", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveParam).mockResolvedValue(
      makeParam({
        key: "notify_url",
        kind: "url",
        value: "https://example.com/hook",
        default: "",
        overridden: true,
      }),
    );
    render(<SettingsPage />);
    const input = await screen.findByLabelText("notify_url");
    expect(input).toHaveAttribute("type", "url");
    await user.type(input, "https://example.com/hook");
    await user.click(screen.getByRole("button", { name: "Save notify_url" }));
    expect(api.saveParam).toHaveBeenCalledWith(
      "notify_url",
      "https://example.com/hook",
    );
  });

  it("saves an empty url to turn notifications off", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [
        makeParam({
          key: "notify_url",
          kind: "url",
          value: "https://example.com/hook",
          default: "",
          overridden: true,
        }),
      ],
      token: { set: false, updated_at: null },
    });
    vi.mocked(api.saveParam).mockResolvedValue(
      makeParam({ key: "notify_url", kind: "url", value: "", default: "" }),
    );
    render(<SettingsPage />);
    await user.clear(await screen.findByLabelText("notify_url"));
    await user.click(screen.getByRole("button", { name: "Save notify_url" }));
    expect(api.saveParam).toHaveBeenCalledWith("notify_url", "");
  });

  it("resets an overridden param", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [makeParam({ value: "opus", overridden: true })],
      token: { set: false, updated_at: null },
    });
    vi.mocked(api.resetParam).mockResolvedValue(makeParam());
    render(<SettingsPage />);
    await user.click(await screen.findByRole("button", { name: "Reset synth_model" }));
    expect(api.resetParam).toHaveBeenCalledWith("synth_model");
    expect(await screen.findByLabelText("synth_model")).toHaveValue("sonnet");
  });

  it("saves the token, clears the input and never renders the value", async () => {
    const user = userEvent.setup();
    const secret = "sk-ant-oat01-secret-value";
    vi.mocked(api.saveToken).mockResolvedValue({
      set: true,
      updated_at: "2026-11-05T10:00:00Z",
    });
    const view = render(<SettingsPage />);
    expect(await screen.findByText("Token is not set")).toBeInTheDocument();
    const input = screen.getByLabelText("New token");
    expect(input).toHaveAttribute("type", "password");
    await user.type(input, secret);
    await user.click(screen.getByRole("button", { name: "Save token" }));
    expect(api.saveToken).toHaveBeenCalledWith(secret);
    expect(await screen.findByText(/Token is set/)).toBeInTheDocument();
    expect(screen.getByLabelText("New token")).toHaveValue("");
    expect(view.container.innerHTML).not.toContain(secret);
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
  });

  it("clears the token", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getSettings).mockResolvedValue({
      params: [],
      token: { set: true, updated_at: "2026-11-05T10:00:00Z" },
    });
    vi.mocked(api.clearToken).mockResolvedValue({ set: false, updated_at: null });
    render(<SettingsPage />);
    await user.click(await screen.findByRole("button", { name: "Clear token" }));
    expect(await screen.findByText("Token is not set")).toBeInTheDocument();
  });

  it("shows token save errors without echoing the value", async () => {
    const user = userEvent.setup();
    vi.mocked(api.saveToken).mockRejectedValue(new api.ApiError("token rejected", 422));
    render(<SettingsPage />);
    await user.type(await screen.findByLabelText("New token"), "abc123");
    await user.click(screen.getByRole("button", { name: "Save token" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("token rejected");
  });

  it("shows a load error", async () => {
    vi.mocked(api.getSettings).mockRejectedValue(new Error("down"));
    render(<SettingsPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("down");
  });

  describe("sync section", () => {
    const syncInclude = makeParam({
      key: "sync_include",
      kind: "lines",
      value: "global/skills\nprojects/*/memory",
      default: "global/skills",
    });
    const syncExclude = makeParam({
      key: "sync_exclude",
      kind: "lines",
      value: "global/skills/.trash",
      default: "global/skills/.trash",
    });

    beforeEach(() => {
      vi.mocked(api.getSettings).mockResolvedValue({
        params: [makeParam(), syncInclude, syncExclude],
        token: { set: false, updated_at: null },
      });
    });

    it("renders a lines param as a textarea and saves its text as is", async () => {
      const user = userEvent.setup();
      vi.mocked(api.saveParam).mockResolvedValue({
        ...syncInclude,
        value: "global/skills\nglobal/rules",
        overridden: true,
      });
      render(<SettingsPage />);
      const box = await screen.findByLabelText("sync_include");
      expect(box.tagName).toBe("TEXTAREA");
      expect(box).toHaveValue("global/skills\nprojects/*/memory");
      await user.clear(box);
      await user.type(box, "global/skills{Enter}global/rules");
      await user.click(screen.getByRole("button", { name: "Save sync_include" }));
      expect(api.saveParam).toHaveBeenCalledWith(
        "sync_include",
        "global/skills\nglobal/rules",
      );
    });

    it("shows the sync params in their own section, not in the general list", async () => {
      render(<SettingsPage />);
      expect(await screen.findByRole("heading", { name: "Sync" })).toBeInTheDocument();
      expect(screen.getByLabelText("sync_include")).toBeInTheDocument();
      expect(screen.getByLabelText("sync_exclude")).toBeInTheDocument();
      expect(screen.getByLabelText("synth_model")).toBeInTheDocument();
    });

    it("shows the machines table with an old agent row and unused details", async () => {
      vi.mocked(api.getSyncMachines).mockResolvedValue({
        server: { include: ["global/skills"], exclude: [] },
        machines: [
          makeSyncMachine({
            unused: 25,
            unused_sample: ["global/rules/a.md", "global/rules/b.md"],
          }),
          makeSyncMachine({
            id: "beta-laptop",
            has_lists: false,
            lists: undefined,
            sent: 3,
          }),
        ],
      });
      render(<SettingsPage />);
      expect(
        await screen.findByText(/Each machine decides what it sends and receives/),
      ).toBeInTheDocument();
      expect(await screen.findByText("alpha-pc")).toBeInTheDocument();
      expect(screen.getByText("beta-laptop")).toBeInTheDocument();
      expect(screen.getByText("Old agent — no lists")).toBeInTheDocument();
      expect(screen.getByText("Yes")).toBeInTheDocument();
      expect(screen.getByText("local")).toBeInTheDocument();
      expect(screen.getByText("-")).toBeInTheDocument();
      expect(screen.getByText("global/rules/a.md")).toBeInTheDocument();
      expect(screen.getByText("and 23 more")).toBeInTheDocument();
      expect(screen.getByText("alpha-pc lists")).toBeInTheDocument();
      expect(screen.queryByText("beta-laptop lists")).not.toBeInTheDocument();
    });

    it("shows one block per root with its kind, path and lists", async () => {
      vi.mocked(api.getSyncMachines).mockResolvedValue({
        server: { include: [], exclude: [] },
        machines: [
          makeSyncMachine({
            lists: {
              conflict: "remote",
              roots: [
                {
                  name: "claude",
                  path: "~/.claude",
                  kind: "claude",
                  send: { include: ["skills"], exclude: [] },
                  receive: { include: [], exclude: [] },
                },
                {
                  name: "tool",
                  path: "~/.tool",
                  kind: "plain",
                  send: { include: ["notes"], exclude: ["notes/tmp"] },
                  receive: { include: ["shared"], exclude: [] },
                },
              ],
            },
          }),
        ],
      });
      render(<SettingsPage />);
      expect(await screen.findByText("claude")).toBeInTheDocument();
      expect(screen.getByText("tool")).toBeInTheDocument();
      expect(screen.getByText("~/.claude")).toBeInTheDocument();
      expect(screen.getByText("~/.tool")).toBeInTheDocument();
      expect(screen.getByText(/Kind: plain/)).toBeInTheDocument();
      expect(screen.getByText("notes/tmp")).toBeInTheDocument();
      expect(screen.getByText("shared")).toBeInTheDocument();
      expect(screen.getByText("remote")).toBeInTheDocument();
      expect(screen.queryByText("No roots configured")).not.toBeInTheDocument();
    });

    it("shows a text when a machine has lists but no roots", async () => {
      vi.mocked(api.getSyncMachines).mockResolvedValue({
        server: { include: [], exclude: [] },
        machines: [makeSyncMachine({ lists: { conflict: "local", roots: [] } })],
      });
      render(<SettingsPage />);
      expect(await screen.findByText("No roots configured")).toBeInTheDocument();
    });

    it("shows no more line when the sample is complete", async () => {
      vi.mocked(api.getSyncMachines).mockResolvedValue({
        server: { include: [], exclude: [] },
        machines: [makeSyncMachine({ unused: 1, unused_sample: ["global/rules/a.md"] })],
      });
      render(<SettingsPage />);
      expect(await screen.findByText("global/rules/a.md")).toBeInTheDocument();
      expect(screen.queryByText(/more$/)).not.toBeInTheDocument();
    });

    it("reloads the machines table after a sync param is saved", async () => {
      const user = userEvent.setup();
      vi.mocked(api.saveParam).mockResolvedValue({ ...syncExclude, value: "x", overridden: true });
      render(<SettingsPage />);
      await screen.findByLabelText("sync_exclude");
      await waitFor(() => {
        expect(api.getSyncMachines).toHaveBeenCalledTimes(1);
      });
      await user.type(screen.getByLabelText("sync_exclude"), "x");
      await user.click(screen.getByRole("button", { name: "Save sync_exclude" }));
      await waitFor(() => {
        expect(api.getSyncMachines).toHaveBeenCalledTimes(2);
      });
    });

    it("does not reload the machines table after a general param is saved", async () => {
      const user = userEvent.setup();
      vi.mocked(api.saveParam).mockResolvedValue(makeParam({ value: "opus", overridden: true }));
      render(<SettingsPage />);
      await user.selectOptions(await screen.findByLabelText("synth_model"), "opus");
      await user.click(screen.getByRole("button", { name: "Save synth_model" }));
      await screen.findByText("overridden");
      expect(api.getSyncMachines).toHaveBeenCalledTimes(1);
    });

    it("shows the machines load error", async () => {
      vi.mocked(api.getSyncMachines).mockRejectedValue(new Error("machines down"));
      render(<SettingsPage />);
      expect(await screen.findByRole("alert")).toHaveTextContent("machines down");
    });
  });
});
