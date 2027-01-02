import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { testRender } from "./testRender";
import { TrendLabel } from "./TrendLabel";

describe("TrendLabel", () => {
  it.each([
    ["better", "Getting better", "tabler-icon-arrow-down"],
    ["worse", "Getting worse", "tabler-icon-arrow-up"],
    ["same", "No clear change", "tabler-icon-minus"],
    ["unknown", "Too early to say", "tabler-icon-hourglass"],
  ] as const)("shows %s as text with an icon", (trend, text, icon) => {
    const { container } = testRender(<TrendLabel trend={trend} />);
    expect(screen.getByText(text)).toBeInTheDocument();
    expect(container.querySelector(`.${icon}`)).toHaveAttribute("aria-hidden", "true");
  });
});
