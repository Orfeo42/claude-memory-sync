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

  it("shows an image as text when asked", () => {
    const { container } = testRender(
      <Markdown content={"![chart](https://example.invalid/a.png)"} imagesAsText />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByText("[image: chart]")).toBeInTheDocument();
  });

  it("keeps the default soft breaks", () => {
    const { container } = testRender(<Markdown content={"one\ntwo"} />);
    expect(container.querySelector("br")).toBeNull();
  });

  it.each([
    ["a soft break", "one\ntwo"],
    ["a hard break of two spaces", "one  \ntwo"],
    ["a hard break of a backslash", "one\\\ntwo"],
  ])("shows %s as exactly one line break", (_, content) => {
    const { container } = testRender(<Markdown content={content} keepLineBreaks />);
    expect(container.querySelectorAll("br")).toHaveLength(1);
    expect(container.querySelector("p")).toHaveTextContent("one two");
  });

  it("keeps the break of a list item with a nested list", () => {
    const { container } = testRender(
      <Markdown content={"- one\ntwo\n  - nested"} keepLineBreaks />,
    );
    const item = container.querySelector("li");
    expect(item?.querySelectorAll("br")).toHaveLength(1);
    expect(item?.querySelector("ul")).toHaveTextContent("nested");
  });

  it("leaves code blocks unchanged", () => {
    const { container } = testRender(
      <Markdown content={"```\none\ntwo\n```"} keepLineBreaks />,
    );
    expect(container.querySelector("br")).toBeNull();
    expect(container.querySelector("pre code")?.textContent).toBe("one\ntwo\n");
  });
});
