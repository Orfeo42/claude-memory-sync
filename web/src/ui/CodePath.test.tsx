import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { CodePath } from "./CodePath";
import { testRender } from "./testRender";

describe("CodePath", () => {
  it("shows the full path in a tooltip on keyboard focus", async () => {
    testRender(<CodePath path="a/b/c.md" truncate />);
    await userEvent.tab();
    expect(await screen.findByRole("tooltip")).toHaveTextContent("a/b/c.md");
  });
});
