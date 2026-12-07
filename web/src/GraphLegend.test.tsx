import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { GraphLegend } from "./GraphLegend";

describe("GraphLegend", () => {
  it("lists the topic and project node kinds", () => {
    render(<GraphLegend />);
    expect(screen.getByText("topic")).toBeInTheDocument();
    expect(screen.getByText("project")).toBeInTheDocument();
  });

  it("lists the topic, parent and project edges", () => {
    render(<GraphLegend />);
    expect(screen.getByText("topic edge")).toBeInTheDocument();
    expect(screen.getByText("parent edge")).toBeInTheDocument();
    expect(screen.getByText("project edge (shown on selection)")).toBeInTheDocument();
  });

  it("states the reading direction", () => {
    render(<GraphLegend />);
    expect(screen.getByText("centre = most general, outward = more specific")).toBeInTheDocument();
  });
});
