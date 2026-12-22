import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ConfirmButton } from "./ConfirmButton";
import { testRender } from "./testRender";

describe("ConfirmButton", () => {
  it("confirms only from the dialog", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    testRender(
      <ConfirmButton label="Revoke" title="Revoke token" message="Sure?" onConfirm={onConfirm} />,
    );
    await user.click(screen.getByRole("button", { name: "Revoke" }));
    await user.click(await screen.findByRole("button", { name: "Cancel" }));
    expect(onConfirm).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Revoke" }));
    const dialog = await screen.findByRole("dialog", { name: "Revoke token" });
    await user.click(within(dialog).getByRole("button", { name: "Revoke" }));
    expect(onConfirm).toHaveBeenCalledOnce();
  });
});
