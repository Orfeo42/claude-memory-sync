import { DEFAULT_THEME, mergeMantineTheme } from "@mantine/core";
import { describe, expect, it } from "vitest";
import { cssVariablesResolver, theme } from "./theme";

const AA_TEXT = 4.5;

const luminance = (hex: string): number => {
  const channel = (start: number): number => {
    const value = parseInt(hex.slice(start, start + 2), 16) / 255;
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
};

const contrast = (first: string, second: string): number => {
  const [low = 0, high = 0] = [luminance(first), luminance(second)].sort((a, b) => a - b);
  return (high + 0.05) / (low + 0.05);
};

const merged = mergeMantineTheme(DEFAULT_THEME, theme);
const resolved = cssVariablesResolver(merged);
const indigo = DEFAULT_THEME.colors.indigo;
const LIGHT_BODY = "#ffffff";
const DARK_BODY = DEFAULT_THEME.colors.dark[7];
const NAMES = [
  "--mantine-color-dimmed",
  "--mantine-color-placeholder",
  "--mantine-color-error",
] as const;

describe("theme", () => {
  it("keeps every font size at 14px or above", () => {
    for (const size of Object.values(merged.fontSizes)) {
      expect(parseFloat(size) * 16).toBeGreaterThanOrEqual(14);
    }
    expect(merged.fontSizes.md).toBe("1rem");
  });

  it.each(NAMES)("meets AA for %s in both schemes", (name) => {
    expect(contrast(resolved.light[name] ?? "", LIGHT_BODY)).toBeGreaterThanOrEqual(AA_TEXT);
    expect(contrast(resolved.dark[name] ?? "", DARK_BODY)).toBeGreaterThanOrEqual(AA_TEXT);
  });

  it("meets AA for filled buttons and links", () => {
    expect(contrast(indigo[8], "#ffffff")).toBeGreaterThanOrEqual(AA_TEXT);
    expect(contrast(indigo[8], LIGHT_BODY)).toBeGreaterThanOrEqual(AA_TEXT);
    expect(contrast(indigo[4], DARK_BODY)).toBeGreaterThanOrEqual(AA_TEXT);
  });
});
