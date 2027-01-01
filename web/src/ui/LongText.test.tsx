import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { LongText } from "./LongText";
import { testRender } from "./testRender";

const LIMIT = 1000;
const LONG = `**start** ${"a".repeat(LIMIT)} the end`;

describe("LongText", () => {
  it("folds a long text as plain text and opens it", async () => {
    const user = userEvent.setup();
    const { container } = testRender(<LongText content={LONG} />);
    expect(screen.queryByText(/the end/)).toBeNull();
    expect(screen.getByText(/\*\*start\*\*/).textContent).toHaveLength(LIMIT);
    expect(container.querySelector("strong")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Show all" }));
    expect(screen.getByText(/the end/)).toBeInTheDocument();
    expect(container.querySelector("strong")).toHaveTextContent("start");
    await user.click(screen.getByRole("button", { name: "Show less" }));
    expect(screen.queryByText(/the end/)).toBeNull();
  });

  it("shows a short text whole without a button", () => {
    testRender(<LongText content={"a".repeat(LIMIT)} />);
    expect(screen.getByText("a".repeat(LIMIT))).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("does not split a character in two", () => {
    testRender(<LongText content={"😀".repeat(LIMIT + 1)} plain />);
    expect(screen.getByText(/😀/).textContent).toBe("😀".repeat(LIMIT));
  });
});
