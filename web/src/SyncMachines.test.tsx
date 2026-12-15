import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { SyncMachinesTable } from "./SyncMachines";
import { makeSyncMachine } from "./testData";
import type { SyncAccess, SyncMachine } from "./types";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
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
    server: { include: [], exclude: [] },
    machines,
  });
};

describe("SyncMachinesTable access", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    load([]);
  });

  it("renders the three access states", async () => {
    load([
      makeSyncMachine({ id: "alpha-pc", access: null }),
      makeSyncMachine({ id: "beta-laptop", access: access() }),
      makeSyncMachine({
        id: "gamma-pc",
        access: access({ id: "aa", revoked_at: "2026-12-03T08:00:00Z" }),
      }),
    ]);
    render(<SyncMachinesTable reloadKey={0} />);
    expect(await screen.findByText("No token")).toBeInTheDocument();
    expect(screen.getByText(/^Active since/)).toBeInTheDocument();
    expect(screen.getByText(/^Revoked/)).toBeInTheDocument();
  });

  it("shows the rotation date when present", async () => {
    load([
      makeSyncMachine({
        access: access({ rotated_at: "2026-12-05T08:00:00Z" }),
      }),
    ]);
    render(<SyncMachinesTable reloadKey={0} />);
    const expected = new Date("2026-12-05T08:00:00Z").toLocaleString();
    expect(
      await screen.findByText(`Active since ${expected}`),
    ).toBeInTheDocument();
  });

  it("shows Never for a machine that never pushed", async () => {
    load([makeSyncMachine({ last_push: null })]);
    render(<SyncMachinesTable reloadKey={0} />);
    expect(await screen.findByText("Never")).toBeInTheDocument();
  });

  it("offers revoke only for an active token", async () => {
    load([
      makeSyncMachine({ id: "alpha-pc", access: null }),
      makeSyncMachine({ id: "beta-laptop", access: access() }),
      makeSyncMachine({
        id: "gamma-pc",
        access: access({ id: "aa", revoked_at: "2026-12-03T08:00:00Z" }),
      }),
    ]);
    render(<SyncMachinesTable reloadKey={0} />);
    expect(
      await screen.findByRole("button", { name: "Revoke beta-laptop" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Revoke alpha-pc" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Revoke gamma-pc" }),
    ).not.toBeInTheDocument();
  });

  it("issues a token without confirmation when none is active and shows it once", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: null })]);
    vi.mocked(api.issueMachineToken).mockResolvedValue({
      access: access(),
      token: "cms_test-token",
    });
    render(<SyncMachinesTable reloadKey={0} />);
    await user.click(
      await screen.findByRole("button", { name: "New token for alpha-pc" }),
    );
    expect(api.issueMachineToken).toHaveBeenCalledWith("alpha-pc");
    expect(await screen.findByText("cms_test-token")).toBeInTheDocument();
    expect(screen.getByText(/shown only once/)).toBeInTheDocument();
    expect(screen.getByText("MEMORY_TOKEN")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy token" }),
    ).toBeInTheDocument();
    expect(api.getSyncMachines).toHaveBeenCalledTimes(2);

    await user.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByText("cms_test-token")).not.toBeInTheDocument();
  });

  it("asks for confirmation before replacing an active token", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    vi.mocked(api.issueMachineToken).mockResolvedValue({
      access: access({ rotated_at: "2026-12-05T08:00:00Z" }),
      token: "cms_test-token",
    });
    render(<SyncMachinesTable reloadKey={0} />);
    await user.click(
      await screen.findByRole("button", { name: "New token for alpha-pc" }),
    );
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    expect(screen.getByText(/current token stops working/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(api.issueMachineToken).not.toHaveBeenCalled();

    await user.click(
      screen.getByRole("button", { name: "New token for alpha-pc" }),
    );
    await user.click(screen.getByRole("button", { name: "Confirm new token" }));
    expect(api.issueMachineToken).toHaveBeenCalledWith("alpha-pc");
    expect(await screen.findByText("cms_test-token")).toBeInTheDocument();
  });

  it("asks for confirmation before revoking", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    vi.mocked(api.revokeMachineAccess).mockResolvedValue();
    render(<SyncMachinesTable reloadKey={0} />);
    await user.click(
      await screen.findByRole("button", { name: "Revoke alpha-pc" }),
    );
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
    vi.mocked(api.revokeMachineAccess).mockRejectedValue(
      new Error("not found"),
    );
    render(<SyncMachinesTable reloadKey={0} />);
    await user.click(
      await screen.findByRole("button", { name: "Revoke alpha-pc" }),
    );
    await user.click(screen.getByRole("button", { name: "Confirm revoke" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("not found");
  });

  it("adds a machine through the form", async () => {
    const user = userEvent.setup();
    vi.mocked(api.issueMachineToken).mockResolvedValue({
      access: access(),
      token: "cms_test-token",
    });
    render(<SyncMachinesTable reloadKey={0} />);
    const add = await screen.findByRole("button", { name: "Add machine" });
    expect(add).toBeDisabled();
    await user.type(screen.getByLabelText("Machine name"), "beta-laptop");
    await user.click(add);
    expect(api.issueMachineToken).toHaveBeenCalledWith("beta-laptop");
    expect(await screen.findByText("cms_test-token")).toBeInTheDocument();
    expect(screen.getByLabelText("Machine name")).toHaveValue("");
  });

  it("confirms when the added name already has an active token", async () => {
    const user = userEvent.setup();
    load([makeSyncMachine({ access: access() })]);
    render(<SyncMachinesTable reloadKey={0} />);
    await user.type(await screen.findByLabelText("Machine name"), "alpha-pc");
    await user.click(screen.getByRole("button", { name: "Add machine" }));
    expect(api.issueMachineToken).not.toHaveBeenCalled();
    expect(screen.getByText(/current token stops working/)).toBeInTheDocument();
  });
});
