import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EmptyState } from "./EmptyState";
import { testRender } from "./testRender";

describe("EmptyState", () => {
  it("shows the title, text and action", () => {
    testRender(<EmptyState icon="i" title="Nothing" text="All done" action={<button>Go</button>} />);
    expect(screen.getByRole("heading", { name: "Nothing" })).toBeInTheDocument();
    expect(screen.getByText("All done")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Go" })).toBeInTheDocument();
  });
});
