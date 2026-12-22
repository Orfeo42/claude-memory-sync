import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Diff } from "./Diff";
import { testRender } from "./testRender";

const DIFF = "--- a/x\n+++ b/x\n@@ -1,3 +1,3 @@\n same\n----\n+new\n";

describe("Diff", () => {
  it("marks headers, context, removed and added lines", () => {
    testRender(<Diff text={DIFF} />);
    const region = screen.getByRole("region", { name: "Diff" });
    const kinds = [...region.querySelectorAll("[data-kind]")].map((line) =>
      line.getAttribute("data-kind"),
    );
    expect(kinds).toEqual(["meta", "meta", "meta", "context", "removed", "added"]);
  });
});
