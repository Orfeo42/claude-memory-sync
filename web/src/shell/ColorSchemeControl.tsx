import { SegmentedControl, useMantineColorScheme } from "@mantine/core";
import type { JSX } from "react";

const OPTIONS = [
  { value: "auto", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
] as const;

export const ColorSchemeControl = (): JSX.Element => {
  const { colorScheme, setColorScheme } = useMantineColorScheme();

  return (
    <SegmentedControl
      fullWidth
      aria-label="Colour scheme"
      data={[...OPTIONS]}
      value={colorScheme}
      onChange={(value) => {
        const next = OPTIONS.find((option) => option.value === value);
        if (next !== undefined) {
          setColorScheme(next.value);
        }
      }}
    />
  );
};
