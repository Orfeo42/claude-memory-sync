import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatTime } from "../format";
import { RelativeTime } from "./RelativeTime";
import { testRender } from "./testRender";

describe("RelativeTime", () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date("2026-11-02T10:00:00Z") });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it.each([
    ["2026-11-02T09:55:00Z", "5 minutes ago"],
    ["2026-11-02T10:20:00Z", "in 20 minutes"],
    ["2026-11-02T09:59:40Z", "now"],
  ])("formats %s as %s", (value, label) => {
    testRender(<RelativeTime value={value} />);
    expect(screen.getByText(label)).toHaveAttribute("datetime", value);
  });

  it("shows a dash without a value", () => {
    testRender(<RelativeTime value={null} />);
    expect(screen.getByText(formatTime(null))).toBeInTheDocument();
  });
});
