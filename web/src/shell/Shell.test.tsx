import { act, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../api";
import { testRender } from "../ui/testRender";
import { Shell } from "./Shell";

vi.mock("../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../api")>()),
  getSession: vi.fn(),
}));

const renderShell = (): void => {
  testRender(
    <Shell route={{ section: "overview" }}>
      <p>page</p>
    </Shell>,
  );
};

const settled = async (): Promise<void> => {
  await waitFor(() => {
    expect(api.getSession).toHaveBeenCalled();
  });
  await act(async () => {
    await Promise.resolve();
  });
};

describe("Shell log out link", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("links to the logout url", async () => {
    vi.mocked(api.getSession).mockResolvedValue({ logout_url: "/oauth2/sign_out" });
    renderShell();
    expect(await screen.findByRole("link", { name: "Log out" })).toHaveAttribute(
      "href",
      "/oauth2/sign_out",
    );
  });

  it("shows no link without a logout url", async () => {
    vi.mocked(api.getSession).mockResolvedValue({ logout_url: "" });
    renderShell();
    await settled();
    expect(screen.queryByRole("link", { name: "Log out" })).not.toBeInTheDocument();
  });

  it("shows no link and no error when the session cannot be loaded", async () => {
    vi.mocked(api.getSession).mockRejectedValue(new api.ApiError("down", 502));
    renderShell();
    await settled();
    expect(screen.queryByRole("link", { name: "Log out" })).not.toBeInTheDocument();
    expect(screen.queryByText("down")).not.toBeInTheDocument();
  });
});
