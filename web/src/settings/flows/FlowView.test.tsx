import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "../../api";
import { makeFlow, makeFlowChart } from "../../testData";
import { flowDescription } from "../../ui/names";
import { testRender } from "../../ui/testRender";
import { FlowsPage } from "./FlowsPage";

vi.mock("../../api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../api")>()),
  listFlows: vi.fn(),
  getOverview: vi.fn(),
  getFlowChart: vi.fn(),
}));

const lane = async (name: string): Promise<HTMLElement> => screen.findByRole("region", { name });

describe("FlowView", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(api.listFlows).mockResolvedValue([makeFlow({ name: "dream" })]);
    vi.mocked(api.getOverview).mockRejectedValue(new Error("no overview"));
    vi.mocked(api.getFlowChart).mockResolvedValue(makeFlowChart());
  });

  it("shows the flow card and a link back", async () => {
    testRender(<FlowsPage flow="dream" />);
    expect(await screen.findByRole("button", { name: "Run Dream now" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Back to flows" })).toHaveAttribute(
      "href",
      "#/settings/flows",
    );
    expect(api.getFlowChart).toHaveBeenCalledWith("dream", expect.any(AbortSignal));
  });

  it("shows the name and the description once", async () => {
    testRender(<FlowsPage flow="dream" />);
    const card = await screen.findByRole("region", { name: "Dream" });
    expect(screen.getAllByRole("heading", { name: "Dream" })).toHaveLength(1);
    expect(screen.getAllByText(flowDescription("dream"))).toHaveLength(1);
    expect(within(card).queryByRole("heading")).not.toBeInTheDocument();
  });

  it("says on the card that the flow runs", async () => {
    vi.mocked(api.listFlows).mockResolvedValue([makeFlow({ name: "dream", running: true })]);
    testRender(<FlowsPage flow="dream" />);
    const card = await screen.findByRole("region", { name: "Dream" });
    expect(within(card).getByText("running")).toBeInTheDocument();
  });

  it("shows stages and the main line in the order of the API", async () => {
    testRender(<FlowsPage flow="dream" />);
    await lane("Review notes");
    expect(
      screen.getAllByRole("heading", { level: 4 }).map((heading) => heading.textContent),
    ).toEqual(["Review notes", "Lift rules"]);
    const [line] = within(await lane("Review notes")).getAllByRole("list");
    expect(Array.from(line?.children ?? [], (item) => item.textContent)).toEqual([
      expect.stringContaining("Collect notes"),
      expect.stringContaining("Plan changes"),
    ]);
  });

  it("nests a step that goes back inside its target", async () => {
    testRender(<FlowsPage flow="dream" />);
    const [line, branches] = within(await lane("Review notes")).getAllByRole("list");
    const target = line?.children[1];
    expect(target).toContainElement(branches ?? null);
    expect(branches).toHaveTextContent("Check the plan");
    expect(branches).not.toHaveTextContent("Plan changesPlans");
  });

  it("links a step with a prompt and no other step", async () => {
    testRender(<FlowsPage flow="dream" />);
    const stage = await lane("Review notes");
    const links = within(stage).getAllByRole("link");
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "#/settings/prompts/dream-plan");
    expect(links[0]).toHaveTextContent("Plan changes");
    expect(links[0]).toHaveTextContent("Open prompt");
    expect(links[0]).toHaveTextContent("Changed");
  });

  it("marks a stage that is off", async () => {
    testRender(<FlowsPage flow="dream" />);
    const off = await lane("Lift rules");
    expect(within(off).getByText("Off")).toBeInTheDocument();
    expect(off).toHaveAttribute("data-off");
    expect(within(await lane("Review notes")).queryByText("Off")).not.toBeInTheDocument();
  });

  it("shows the condition once and the way back", async () => {
    testRender(<FlowsPage flow="dream" />);
    const stage = await lane("Review notes");
    expect(within(stage).getAllByText("when the plan is rejected")).toHaveLength(1);
    expect(within(stage).getByText("Goes back to Plan changes")).toBeInTheDocument();
    expect(within(stage).getByText("back")).toBeInTheDocument();
  });

  it("shows a chart error and retries", async () => {
    const user = userEvent.setup();
    vi.mocked(api.getFlowChart).mockRejectedValueOnce(new Error("chart down"));
    testRender(<FlowsPage flow="dream" />);
    expect(await screen.findByRole("alert")).toHaveTextContent("chart down");
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(await lane("Review notes")).toBeInTheDocument();
  });

  it("says a flow is unknown", async () => {
    vi.mocked(api.getFlowChart).mockRejectedValue(new api.ApiError("not found", 404));
    testRender(<FlowsPage flow="nope" />);
    expect(await screen.findByRole("heading", { name: "Unknown flow" })).toBeInTheDocument();
    expect(screen.queryByRole("status", { name: "Loading" })).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
