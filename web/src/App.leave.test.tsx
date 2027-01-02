import { act, screen, waitFor, within } from "@testing-library/react";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./api";
import { App } from "./App";
import { makeChange, makeProposal } from "./testData";
import { endSession } from "./ui/testSession";

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  searchGraph: vi.fn(),
  getGraphNode: vi.fn(),
  getLibrary: vi.fn(),
  getLibraryFile: vi.fn(),
  saveLibraryFile: vi.fn(),
  getFootprint: vi.fn(),
  getOverview: vi.fn(),
  getSession: vi.fn(),
  chatLibraryFile: vi.fn(),
  chatProposal: vi.fn(),
  listProposals: vi.fn(),
  listHabitSuggestions: vi.fn(),
  getProposal: vi.fn(),
  decideProposal: vi.fn(),
}));

const PATH = "knowledge/rules/go.md";
const FILE = `#/knowledge/files/${encodeURIComponent(PATH)}`;
const COST = "#/knowledge/cost";
const OVERVIEW = "#/overview";

const moved = async (step: () => void): Promise<void> => {
  await act(async () => {
    const changed = new Promise((resolve) => {
      window.addEventListener("hashchange", resolve, { once: true });
    });
    step();
    await changed;
  });
};

const go = async (hash: string): Promise<void> => {
  await moved(() => {
    window.location.hash = hash;
  });
};

const back = async (): Promise<void> => {
  await moved(() => {
    window.history.back();
  });
};

const forward = async (): Promise<void> => {
  await moved(() => {
    window.history.forward();
  });
};

const arrives = async (hash: string): Promise<void> => {
  await waitFor(() => {
    expect(window.location.hash).toBe(hash);
  });
};

const edit = async (user: UserEvent): Promise<void> => {
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  await user.type(screen.getByRole("textbox", { name: "Content" }), "x");
};

const openFile = async (): Promise<UserEvent> => {
  const user = userEvent.setup();
  window.location.hash = OVERVIEW;
  render(<App />);
  await screen.findByRole("navigation", { name: "Sections" });
  await go(FILE);
  return user;
};

const editor = (): HTMLElement => screen.getByRole("textbox", { name: "Content" });

const reloadIsBlocked = (): boolean => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};

const shows = async (title: string): Promise<void> => {
  expect(await screen.findByRole("heading", { level: 2, name: title })).toBeInTheDocument();
};

const press = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(await screen.findByRole("button", { name }));
};

const tab = async (name: string): Promise<void> => {
  await moved(() => {
    screen.getByRole("tab", { name }).click();
  });
};

const openProposal = async (): Promise<UserEvent> => {
  const user = userEvent.setup();
  window.location.hash = "#/inbox/p1";
  render(<App />);
  await screen.findByRole("textbox", { name: "Message" });
  return user;
};

describe("leaving an unsaved edit", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.getSession).mockResolvedValue({ logout_url: "" });
    vi.mocked(api.getLibraryFile).mockResolvedValue({ path: PATH, content: "# Go\n", sha256: "s", siblings: [] });
    vi.mocked(api.getGraphNode).mockRejectedValue(new api.ApiError("none", 404));
    vi.mocked(api.getLibrary).mockResolvedValue({ always_loaded_bytes: 0, files: [] });
    vi.mocked(api.saveLibraryFile).mockResolvedValue(makeChange());
    vi.mocked(api.getFootprint).mockRejectedValue(new Error("no cost"));
    vi.mocked(api.getOverview).mockRejectedValue(new Error("no overview"));
    vi.mocked(api.chatProposal).mockResolvedValue("because");
    vi.mocked(api.listHabitSuggestions).mockResolvedValue([]);
    vi.mocked(api.listProposals).mockResolvedValue([makeProposal({ id: "p1" }), makeProposal({ id: "p2" })]);
    vi.mocked(api.getProposal).mockImplementation((id) =>
      Promise.resolve({ proposal: makeProposal({ id }), events: [] }),
    );
    vi.mocked(api.decideProposal).mockResolvedValue({ proposal: makeProposal({ id: "p1" }), apply_started: true });
  });

  it("asks on a navbar link and keeps the page and the draft", async () => {
    const user = await openFile();
    await edit(user);
    const navbar = screen.getByRole("navigation", { name: "Sections" });
    await moved(() => {
      within(navbar).getByRole("link", { name: "Overview" }).click();
    });
    await press(user, "Keep editing");
    await arrives(FILE);
    expect(editor()).toHaveValue("# Go\nx");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("goes to the wanted page on discard from a tab", async () => {
    const user = await openFile();
    await edit(user);
    await tab("Cost");
    await press(user, "Discard edit");
    await shows("Cost");
    expect(window.location.hash).toBe(COST);
    expect(screen.queryByRole("textbox", { name: "Content" })).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks on browser back, and forward works after discard", async () => {
    const user = await openFile();
    await edit(user);
    await back();
    await press(user, "Discard edit");
    await shows("Overview");
    expect(window.location.hash).toBe(OVERVIEW);
    await forward();
    expect(await screen.findByRole("button", { name: "Edit" })).toBeInTheDocument();
    expect(window.location.hash).toBe(FILE);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks on browser forward and goes there on discard", async () => {
    const user = await openFile();
    await go(COST);
    await back();
    await edit(user);
    await forward();
    expect(editor()).toHaveValue("# Go\nx");
    await press(user, "Discard edit");
    await shows("Cost");
    expect(window.location.hash).toBe(COST);
  });

  it("goes back from two adjacent entries with the same address", async () => {
    const user = await openFile();
    window.history.pushState("copy", "", FILE);
    await edit(user);
    window.history.back();
    await waitFor(() => {
      expect(window.history.state).not.toBe("copy");
    });
    await back();
    await press(user, "Discard edit");
    await shows("Overview");
    expect(window.location.hash).toBe(OVERVIEW);
  });

  it("opens the last of two moves made while the question is open", async () => {
    const user = await openFile();
    await edit(user);
    await go(COST);
    await go("#/knowledge/insights");
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    await press(user, "Discard edit");
    await shows("Insights");
    expect(window.location.hash).toBe("#/knowledge/insights");
  });

  it("withdraws the question when the edited page comes back by itself", async () => {
    const user = await openFile();
    await edit(user);
    await go(COST);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await back();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(editor()).toHaveValue("# Go\nx");
  });

  it("asks again for the same link after keep", async () => {
    const user = await openFile();
    await edit(user);
    await tab("Cost");
    await press(user, "Keep editing");
    await arrives(FILE);
    await tab("Cost");
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("treats Escape as keep", async () => {
    const user = await openFile();
    await edit(user);
    await go(COST);
    await screen.findByRole("dialog");
    await user.keyboard("{Escape}");
    await arrives(FILE);
    expect(editor()).toHaveValue("# Go\nx");
  });

  it("does not ask after keep and save", async () => {
    const user = await openFile();
    await edit(user);
    await tab("Cost");
    await press(user, "Keep editing");
    await press(user, "Preview changes");
    await press(user, "Save");
    await waitFor(() => {
      expect(reloadIsBlocked()).toBe(false);
    });
    await tab("Cost");
    await shows("Cost");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("blocks closing or reloading only while the draft is unsaved", async () => {
    const user = await openFile();
    await press(user, "Edit");
    expect(reloadIsBlocked()).toBe(false);
    await user.type(editor(), "x");
    expect(reloadIsBlocked()).toBe(true);
    await user.type(editor(), "{Backspace}");
    expect(reloadIsBlocked()).toBe(false);
  });

  it("asks once when the editor and the chat are both unsaved", async () => {
    const user = await openFile();
    await edit(user);
    await user.click(screen.getByRole("tab", { name: "Improve with chat" }));
    await user.type(screen.getByRole("textbox", { name: "Message" }), "shorter");
    await go(COST);
    expect(await screen.findAllByRole("dialog")).toHaveLength(1);
  });

  it("asks for a typed chat message after switching to another tab", async () => {
    const user = await openFile();
    await user.click(await screen.findByRole("tab", { name: "Improve with chat" }));
    await user.type(screen.getByRole("textbox", { name: "Message" }), "shorter");
    await user.click(screen.getByRole("tab", { name: "Content" }));
    expect(reloadIsBlocked()).toBe(true);
    await go(COST);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("asks before leaving a file chat with messages", async () => {
    vi.mocked(api.chatLibraryFile).mockResolvedValue("sure");
    const user = await openFile();
    await user.click(await screen.findByRole("tab", { name: "Improve with chat" }));
    await user.type(screen.getByRole("textbox", { name: "Message" }), "shorter{Enter}");
    await screen.findByText("sure");
    await go(COST);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("asks before another proposal drops typed discussion text", async () => {
    const user = await openProposal();
    await user.type(screen.getByRole("textbox", { name: "Message" }), "why");
    await go("#/inbox/p2");
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("keeps discussion messages between proposals and asks on leaving the inbox", async () => {
    const user = await openProposal();
    await user.type(screen.getByRole("textbox", { name: "Message" }), "why{Enter}");
    await screen.findByText("because");
    await go("#/inbox/p2");
    expect(screen.queryByRole("dialog")).toBeNull();
    await go(COST);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("does not ask for the discussion of a decided proposal", async () => {
    const user = await openProposal();
    await user.type(screen.getByRole("textbox", { name: "Message" }), "why{Enter}");
    await screen.findByText("because");
    await press(user, "Approve");
    await waitFor(() => {
      expect(reloadIsBlocked()).toBe(false);
    });
    await go(COST);
    await shows("Cost");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the warning at session end when the edit cannot be stored", async () => {
    const user = await openFile();
    await edit(user);
    const full = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("full", "QuotaExceededError");
    });
    await endSession();
    full.mockRestore();
    expect(reloadIsBlocked()).toBe(true);
  });

  it("stores the edit and the edited page, without a warning, when the session ends while asking", async () => {
    window.sessionStorage.clear();
    const user = await openFile();
    await edit(user);
    await go(COST);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    const later = vi.spyOn(Date, "now").mockReturnValue(Date.now() + 60_000);
    await endSession();
    later.mockRestore();
    expect(window.location.hash).toBe(COST);
    expect(window.sessionStorage.getItem("session:view:/")).toBe(FILE);
    expect(window.sessionStorage.getItem(`session:draft:/ file:${PATH}`)).not.toBeNull();
    expect(reloadIsBlocked()).toBe(false);
    window.sessionStorage.clear();
  });

  it("remembers the page on screen from the first load, through a move and a keep", async () => {
    window.sessionStorage.clear();
    window.location.hash = FILE;
    const user = userEvent.setup();
    render(<App />);
    await screen.findByRole("button", { name: "Edit" });
    expect(window.sessionStorage.getItem("session:view:/")).toBe(FILE);
    await go(COST);
    await shows("Cost");
    expect(window.sessionStorage.getItem("session:view:/")).toBe(COST);
    await go(FILE);
    await edit(user);
    await go(COST);
    await press(user, "Keep editing");
    await arrives(FILE);
    expect(window.sessionStorage.getItem("session:view:/")).toBe(FILE);
    window.sessionStorage.clear();
  });
});
