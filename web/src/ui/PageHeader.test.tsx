import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PageHeader } from "./PageHeader";
import { testRender } from "./testRender";

describe("PageHeader", () => {
  it("shows the title, description and actions", () => {
    testRender(<PageHeader title="Inbox" description="Decide" actions={<button>Run</button>} />);
    expect(screen.getByRole("heading", { level: 2, name: "Inbox" })).toBeInTheDocument();
    expect(screen.getByText("Decide")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run" })).toBeInTheDocument();
  });
});
