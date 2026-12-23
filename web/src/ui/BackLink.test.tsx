import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { BackLink } from "./BackLink";
import { testRender } from "./testRender";

describe("BackLink", () => {
  it("is a link named by its text, with a hidden icon", () => {
    testRender(<BackLink href="#/back" label="Back to files" />);
    const link = screen.getByRole("link", { name: "Back to files" });
    expect(link).toHaveAttribute("href", "#/back");
    expect(link.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
  });
});
