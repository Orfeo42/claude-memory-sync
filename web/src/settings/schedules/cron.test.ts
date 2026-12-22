import { describe, expect, it } from "vitest";
import { describeCron } from "./cron";

describe("describeCron", () => {
  it.each([
    ["* * * * *", "Every minute"],
    ["*/1 * * * *", "Every minute"],
    ["*/10 * * * *", "Every 10 minutes"],
    ["*/45 * * * *", "Every hour at minutes 0 and 45"],
    ["*/7 * * * *", "Every 7 minutes, starting again each hour"],
    ["0 * * * *", "Every hour"],
    ["15 * * * *", "Every hour at minute 15"],
    ["0 */6 * * *", "Every 6 hours"],
    ["30 */1 * * *", "Every hour at minute 30"],
    ["0 1 * * *", "Every day at 01:00"],
    ["5 23 * * *", "Every day at 23:05"],
    ["0 1 * * 0", "Every Sunday at 01:00"],
    ["0 1 15 * *", "Every month on day 15 at 01:00"],
    ["0 1 1 1 *", "Once a year on 1 January at 01:00"],
  ])("describes %s", (expression, words) => {
    expect(describeCron(expression)).toBe(words);
  });

  it.each([
    "@daily",
    "0 1 * *",
    "0 1-5 * * *",
    "0,30 * * * *",
    "0 */5 * * *",
    "0 25 * * *",
    "61 * * * *",
    "*/90 * * * *",
    "0 1 * * 9",
    "0 1 1 13 *",
    "0 1 1 * 1",
    "not a cron",
  ])("falls back to the raw expression for %s", (expression) => {
    expect(describeCron(expression)).toBe(expression);
  });
});
