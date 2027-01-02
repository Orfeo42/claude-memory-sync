import { Group, Text } from "@mantine/core";
import { IconArrowDown, IconArrowUp, IconHourglass, IconMinus } from "@tabler/icons-react";
import type { Icon } from "@tabler/icons-react";
import type { JSX } from "react";
import type { HabitTrend } from "../types";

const ICON_SIZE = 18;

const TRENDS: Record<HabitTrend, { text: string; icon: Icon; color: string }> = {
  better: { text: "Getting better", icon: IconArrowDown, color: "var(--mantine-color-green-9)" },
  worse: { text: "Getting worse", icon: IconArrowUp, color: "var(--mantine-color-error)" },
  same: { text: "No clear change", icon: IconMinus, color: "currentColor" },
  unknown: { text: "Too early to say", icon: IconHourglass, color: "currentColor" },
};

type Props = {
  trend: HabitTrend;
};

export const TrendLabel = ({ trend }: Props): JSX.Element => {
  const { text, icon: TrendIcon, color } = TRENDS[trend];
  return (
    <Group component="span" gap={4} wrap="nowrap">
      <TrendIcon aria-hidden size={ICON_SIZE} color={color} />
      <Text span size="sm" fw={600}>
        {text}
      </Text>
    </Group>
  );
};
