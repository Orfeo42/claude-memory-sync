import { notifications } from "@mantine/notifications";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makeSyncMachine } from "../../testData";
import type { SyncAccess, SyncMachine } from "../../types";
import { testRender } from "../../ui/testRender";
import { MachinesPage } from "./MachinesPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  getSyncMachines: vi.fn(),
  issueMachineToken: vi.fn(),
  revokeMachineAccess: vi.fn(),
}));

const access = (overrides: Partial<SyncAccess> = {}): SyncAccess => ({
  id: "9f0c",
  created_at: "2026-12-01T08:00:00Z",
  rotated_at: null,
  revoked_at: null,
  ...overrides,
});

const load = (machines: SyncMachine[]): void => {
  vi.mocked(api.getSyncMachines).mockResolvedValue({
    server: { include: ["global/agents"], exclude: [] },
    machines,
  });
};

const card = async (name: string): Promise<HTMLElement> => screen.findByRole("region", { name });

const issueWorks = (): void => {
  vi.mocked(api.issueMachineToken).mockResolvedValue({ access: access(), token: "cms_test-token" });
};

describe("MachinesPage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(notifications, "show").mockReturnValue("id");
    load([]);
  });

  it("shows the three token states, the rotation date and never pushed", async () => {
    load([
      makeSyncMachine({ id: "alpha-pc", access: null, last_push: null }),
      makeSyncMachine({
        id: "beta-laptop",
        access: access({ rotated_at: "2026-12-05T08:00:00Z" }),
      }),
      makeSyncMachine({
        id: "gamma-pc",
        access: access({ id: "aa", revoked_at: "2026-12-03T08:00:00Z" }),
      }),
    ]);
    testRender(<MachinesPage />);
    const alpha = await card("alpha-pc");
    expect(within(alpha).getByText("No token")).toBeInTheDocument();
    expect(within(alpha).getByText(/Last push:/)).toHaveTextContent("never");
    expect(within(alpha).queryByRole("button", { name: "Revoke" })).not.toBeInTheDocument();
    const beta = await card("beta-laptop");
    expect(within(beta).getByText("Active")).toBeInTheDocument();
    expect(beta.querySelector('time[datetime="2026-12-05T08:00:00Z"]')).not.toBeNull();
    expect(within(beta).getByRole("button", { name: "Revoke" })).toBeInTheDocument();
    const gamma = await card("gamma-pc");
    expect(within(gamma).getByText("Revoked")).toBeInTheDocument();
    expect(within(gamma).queryByRole("button", { name: "Revoke" })).not.toBeInTheDocument();
  });

  it("shows files, the unused sample, the conflict setting and the lists", async () => {
    const user = userEvent.setup();
    load([
      makeSyncMachine({
        unused: 25,
        unused_sample: ["global/rules/a.md", "global/rules/b.md"],
      }),
    ]);
    testRender(<MachinesPage />);
    const machine = await card("alpha-pc");
    expect(within(machine).getByText("Files sent: 12")).toBeInTheDocument();
    expect(within(machine).getByText("Sent but not used by the server: 25")).toBeInTheDocument();
    expect(within(machine).getByText(/This machine wins/)).toBeInTheDocument();
    await user.click(within(machine).getByRole("button", { name: "Files not used" }));
    await waitFor(() => {
      expect(within(machine).getByText("global/rules/a.md")).toBeVisible();
    });
    expect(within(machine).getByText("and 23 more")).toBeInTheDocument();
    await user.click(within(machine).getByRole("button", { name: "Send and receive lists" }));
    expect(within(machine).getByText("~/.claude")).toBeInTheDocument();
    expect(within(machine).getByText("Claude folder")).toBeInTheDocument();
    expect(within(machine).getByText("global/skills/.trash")).toBeInTheDocument();
    expect(screen.getByText("global/agents")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "General" })).toHaveAttribute(
      "href",
      "#/settings/general",
    );
  });

  it("explains a server-wins conflict, a complete sample and an empty root list", async () => {
    const user = userEvent.setup();
    load([
      makeSyncMachine({
        unused: 1,
        unused_sample: ["global/rules/a.md"],
        lists: { conflict: "remote", roots: [] },
      }),
    ]);
    testRender(<MachinesPage />);
    expect(await screen.findByText(/The server wins/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Send and receive lists" }));
    expect(screen.getByText("No roots configured")).toBeInTheDocument();
    expect(screen.queryByText(/more$/)).not.toBeInTheDocument();
  });

  it("says when an old agent reports no lists", async () => {
    load([makeSyncMachine({ has_lists: false, lists: undefined })]);
    testRender(<MachinesPage />);
    expect(await screen.findByText(/Old agent/)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Send and receive lists" }),
    ).not.toBeInTheDocument();
  });

  it("issues a token without confirmation when none is active and shows it once", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: null })]);
    issueWorks();
    const view = testRender(<MachinesPage />);
    await user.click(await screen.findByRole("button", { name: "New token" }));
    expect(api.issueMachineToken).toHaveBeenCalledWith("alpha-pc");
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("cms_test-token")).toBeInTheDocument();
    expect(within(dialog).getByText(/shown only once/)).toBeInTheDocument();
    expect(within(dialog).getByText("MEMORY_TOKEN=<the token above>")).toBeInTheDocument();
    expect(
      within(dialog).getByText("/etc/claude-memory-agent/<user>.env"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText("sudo systemctl restart claude-memory-agent@<user>.service"),
    ).toBeInTheDocument();
    expect(dialog).not.toHaveTextContent("MEMORY_SERVER_URL");
    expect(dialog).not.toHaveTextContent("systemctl enable");
    await user.click(within(dialog).getByRole("button", { name: "Copy the command" }));
    expect(await window.navigator.clipboard.readText()).toBe(
      "sudo systemctl restart claude-memory-agent@<user>.service",
    );
    await user.click(within(dialog).getByRole("button", { name: "Copy token" }));
    expect(await within(dialog).findByRole("button", { name: "Copied" })).toBeInTheDocument();
    expect(await window.navigator.clipboard.readText()).toBe("cms_test-token");
    expect(api.getSyncMachines).toHaveBeenCalledTimes(2);
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(view.container.innerHTML).not.toContain("cms_test-token");
    expect(screen.queryByText("cms_test-token")).not.toBeInTheDocument();
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
    expect(window.location.href).not.toContain("cms_test-token");
  });

  it("keeps the token on screen when the reload after issuing fails", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: null })]);
    issueWorks();
    testRender(<MachinesPage />);
    const button = await screen.findByRole("button", { name: "New token" });
    vi.mocked(api.getSyncMachines).mockRejectedValue(new Error("gone"));
    await user.click(button);
    expect(await screen.findByRole("alert")).toHaveTextContent("gone");
    expect(screen.getByText("cms_test-token")).toBeInTheDocument();
  });

  it("asks before replacing an active token", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    issueWorks();
    testRender(<MachinesPage />);
    await user.click(await screen.findByRole("button", { name: "New token" }));
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    expect(screen.getByText(/current token stops working at once/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "New token" }));
    await user.click(screen.getByRole("button", { name: "Confirm new token" }));
    expect(api.issueMachineToken).toHaveBeenCalledWith("alpha-pc");
    expect(await screen.findByText("cms_test-token")).toBeInTheDocument();
  });

  it("asks before revoking and reloads", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    vi.mocked(api.revokeMachineAccess).mockResolvedValue();
    testRender(<MachinesPage />);
    await user.click(await screen.findByRole("button", { name: "Revoke" }));
    expect(api.revokeMachineAccess).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Confirm revoke" }));
    expect(api.revokeMachineAccess).toHaveBeenCalledWith("9f0c");
    await waitFor(() => {
      expect(api.getSyncMachines).toHaveBeenCalledTimes(2);
    });
  });

  it("shows an error when revoking fails", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    vi.mocked(api.revokeMachineAccess).mockRejectedValue(new Error("not found"));
    testRender(<MachinesPage />);
    await user.click(await screen.findByRole("button", { name: "Revoke" }));
    await user.click(screen.getByRole("button", { name: "Confirm revoke" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("not found");
  });

  it("adds a machine by name", async () => {
    const user = userEvent.setup();
    issueWorks();
    testRender(<MachinesPage />);
    const add = await screen.findByRole("button", { name: "Add machine" });
    expect(add).toBeDisabled();
    expect(screen.getByText("No machines yet")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Add a machine"), "test-pc");
    await user.click(add);
    expect(api.issueMachineToken).toHaveBeenCalledWith("test-pc");
    expect(await screen.findByText("cms_test-token")).toBeInTheDocument();
    expect(screen.getByLabelText("Add a machine")).toHaveValue("");
  });

  it("copies the enable and restart commands for a machine that never pushed", async () => {
    const user = userEvent.setup();
    issueWorks();
    testRender(<MachinesPage />);
    await user.type(await screen.findByLabelText("Add a machine"), "test-pc{Enter}");
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Copy the commands" }));
    expect((await window.navigator.clipboard.readText()).split("\n")).toEqual([
      "sudo systemctl enable claude-memory-agent@<user>.service",
      "sudo systemctl restart claude-memory-agent@<user>.service",
    ]);
  });

  it("gives a new machine the whole env file and the enable command", async () => {
    const user = userEvent.setup();
    issueWorks();
    testRender(<MachinesPage />);
    await user.type(await screen.findByLabelText("Add a machine"), "test-pc{Enter}");
    const dialog = await screen.findByRole("dialog");
    for (const name of ["MEMORY_SERVER_URL", "MEMORY_TOKEN", "MEMORY_SLUG_PREFIX"]) {
      expect(dialog).toHaveTextContent(`${name}=<`);
    }
    expect(dialog).toHaveTextContent("mode 600, owned by root");
    expect(dialog).toHaveTextContent("systemctl enable claude-memory-agent@<user>.service");
    expect(dialog).toHaveTextContent("systemctl restart claude-memory-agent@<user>.service");
    expect(dialog).not.toHaveTextContent("enable --now");
    await user.click(within(dialog).getByRole("button", { name: "Copy the env file lines" }));
    const copied = await window.navigator.clipboard.readText();
    expect(copied.split("\n")).toHaveLength(3);
    expect(copied).not.toContain("cms_test-token");
  });

  it("gives a listed machine that never pushed the setup steps", async () => {
    const user = userEvent.setup();
    issueWorks();
    load([makeSyncMachine({ last_push: null, access: null })]);
    testRender(<MachinesPage />);
    await user.click(await screen.findByRole("button", { name: "New token" }));
    expect(await screen.findByRole("dialog")).toHaveTextContent("systemctl enable claude-memory-agent@<user>.service");
  });

  it("keeps the name when issuing fails", async () => {
    const user = userEvent.setup();
    vi.mocked(api.issueMachineToken).mockRejectedValue(new Error("bad name"));
    testRender(<MachinesPage />);
    await user.type(await screen.findByLabelText("Add a machine"), "x{Enter}");
    expect(await screen.findByRole("alert")).toHaveTextContent("bad name");
    expect(screen.getByLabelText("Add a machine")).toHaveValue("x");
  });

  it("confirms when the added name already has an active token", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    testRender(<MachinesPage />);
    await user.type(await screen.findByLabelText("Add a machine"), "alpha-pc{Enter}");
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Add machine" }));
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    expect(screen.getByText(/current token stops working/)).toBeInTheDocument();
  });

  it("shows a load error", async () => {
    vi.mocked(api.getSyncMachines).mockRejectedValue(new Error("machines down"));
    testRender(<MachinesPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("machines down");
  });
});
