import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusBadge } from "./StatusBadge";
import { testRender } from "./testRender";

describe("StatusBadge", () => {
  it.each(["running", "lossy", "pending", "merged", "learned", "undone"] as const)(
    "shows %s as text",
    (status) => {
      testRender(<StatusBadge status={status} />);
      expect(screen.getByText(status)).toBeInTheDocument();
    },
  );
});
