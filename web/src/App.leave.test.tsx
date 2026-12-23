import { act, screen, waitFor, within } from "@testing-library/react";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeChange } from "./testData";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  searchGraph: vi.fn(),
  getGraphNode: vi.fn(),
  getLibrary: vi.fn(),
  getLibraryFile: vi.fn(),
  saveLibraryFile: vi.fn(),
  getFootprint: vi.fn(),
  getOverview: vi.fn(),
}));

const PATH = "knowledge/rules/go.md";
const FILE = `#/knowledge/files/${encodeURIComponent(PATH)}`;
const COST = "#/knowledge/cost";
const OVERVIEW = "#/overview";

const settle = async (): Promise<void> => {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });
};

const go = async (hash: string): Promise<void> => {
  window.location.hash = hash;
  await settle();
};

const travel = async (step: () => void): Promise<void> => {
  step();
  await settle();
};

const arrives = async (hash: string): Promise<void> => {
  await waitFor(() => {
    expect(window.location.hash).toBe(hash);
  });
  await settle();
};

const edit = async (user: UserEvent): Promise<void> => {
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
};

const openFile = async (): Promise<UserEvent> => {
  const user = userEvent.setup();
  window.location.hash = OVERVIEW;
  render(<App />);
  await settle();
  await go(FILE);
  return user;
};

const editor = (): HTMLElement => screen.getByRole("textbox", { name: "Content" });

const reloadIsBlocked = (): boolean => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};

const click = async (user: UserEvent, element: HTMLElement): Promise<void> => {
  await user.click(element);
  await settle();
};

describe("leaving an unsaved edit", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getLibraryFile).mockResolvedValue({ path: PATH, content: "# Go\n", sha256: "s", siblings: [] });
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("none", 404));
    vi.mocked(api.getLibrary).mockResolvedValue({ always_loaded_bytes: 0, files: [] });
    vi.mocked(api.saveLibraryFile).mockResolvedValue(makeChange());
    vi.mocked(api.getFootprint).mockRejectedValue(new Error("no cost"));
    vi.mocked(api.getOverview).mockRejectedValue(new Error("no overview"));
  });

  it("asks on a navbar link and keeps the page and the draft", async () => {
    const user = await openFile();
    await edit(user);
    const navbar = screen.getByRole("navigation", { name: "Sections" });
    await click(user, within(navbar).getByRole("link", { name: "Overview" }));
    await click(user, screen.getByRole("button", { name: "Keep editing" }));
    await arrives(FILE);
    expect(editor()).toHaveValue("# Go\nx");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("goes to the wanted page on discard from a tab", async () => {
    const user = await openFile();
    await edit(user);
    await click(user, screen.getByRole("tab", { name: "Cost" }));
    await click(user, screen.getByRole("button", { name: "Discard edit" }));
    await arrives(COST);
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks on browser back, and back and forward still work after discard", async () => {
    const user = await openFile();
    await edit(user);
    await travel(() => {
      window.history.back();
    });
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await arrives(FILE);
    await click(user, screen.getByRole("button", { name: "Discard edit" }));
    await arrives(OVERVIEW);
    await travel(() => {
      window.history.forward();
    });
    await arrives(FILE);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks on browser forward and goes there on discard", async () => {
    const user = await openFile();
    await go(COST);
    await travel(() => {
      window.history.back();
    });
    await edit(user);
    await travel(() => {
      window.history.forward();
    });
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await arrives(FILE);
    expect(editor()).toHaveValue("# Go\nx");
    await click(user, screen.getByRole("button", { name: "Discard edit" }));
    await arrives(COST);
  });

  it("keeps history intact after refusing a back and does not loop", async () => {
    const user = await openFile();
    await edit(user);
    const length = window.history.length;
    await travel(() => {
      window.history.back();
    });
    await click(user, screen.getByRole("button", { name: "Keep editing" }));
    await settle();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(window.history.length).toBe(length);
    await travel(() => {
      window.history.back();
    });
    await click(user, screen.getByRole("button", { name: "Discard edit" }));
    await arrives(OVERVIEW);
  });

  it("blocks closing or reloading only while the draft is unsaved", async () => {
    const user = await openFile();
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    expect(reloadIsBlocked()).toBe(false);
    await user.type(editor(), "x");
    expect(reloadIsBlocked()).toBe(true);
    await user.type(editor(), "{Backspace}");
    expect(reloadIsBlocked()).toBe(false);
  });

  it("does not ask after the edit is saved", async () => {
    const user = await openFile();
    await edit(user);
    await user.click(screen.getByRole("button", { name: "Preview changes" }));
    await click(user, screen.getByRole("button", { name: "Save" }));
    expect(reloadIsBlocked()).toBe(false);
    await click(user, screen.getByRole("tab", { name: "Cost" }));
    await arrives(COST);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
