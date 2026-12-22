import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Markdown } from "./Markdown";
import { testRender } from "./testRender";

describe("Markdown", () => {
  it("renders markdown as elements", () => {
    testRender(<Markdown content={"# Title\n\n`code`"} />);
    expect(screen.getByRole("heading", { name: "Title" })).toBeInTheDocument();
    expect(screen.getByText("code").tagName).toBe("CODE");
  });
});
