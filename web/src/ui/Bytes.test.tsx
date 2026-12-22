import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Bytes } from "./Bytes";
import { testRender } from "./testRender";

describe("Bytes", () => {
  it("formats the size", () => {
    testRender(<Bytes value={2048} />);
    expect(screen.getByText("2.0 KiB")).toBeInTheDocument();
  });
});
