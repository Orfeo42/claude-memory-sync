import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Loading } from "./Loading";
import { testRender } from "./testRender";

describe("Loading", () => {
  it("announces loading with the requested number of lines", () => {
    testRender(<Loading lines={2} />);
    expect(screen.getByRole("status", { name: "Loading" }).children).toHaveLength(2);
  });
});
