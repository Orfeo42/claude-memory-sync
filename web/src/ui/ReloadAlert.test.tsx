import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ReloadAlert } from "./ReloadAlert";
import { testRender } from "./testRender";

describe("ReloadAlert", () => {
  it("shows nothing without an error", () => {
    testRender(<ReloadAlert error={null} onRetry={vi.fn()} />);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows the error and retries", async () => {
    const onRetry = vi.fn();
    testRender(<ReloadAlert error="down" onRetry={onRetry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("down");
    await userEvent.setup().click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
