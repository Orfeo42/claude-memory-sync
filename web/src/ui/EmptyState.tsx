import { Stack, Text, ThemeIcon, Title } from "@mantine/core";
import type { JSX, ReactNode } from "react";

const ICON_SIZE = 56;
const TEXT_WIDTH = "60ch";

type Props = {
  icon: ReactNode;
  title: string;
  text: string;
  action?: ReactNode;
};

export const EmptyState = ({ icon, title, text, action }: Props): JSX.Element => (
  <Stack align="center" gap="sm" py="xl" ta="center">
    <ThemeIcon variant="light" size={ICON_SIZE} radius="xl" aria-hidden>
      {icon}
    </ThemeIcon>
    <Title order={3}>{title}</Title>
    <Text c="dimmed" maw={TEXT_WIDTH}>
      {text}
    </Text>
    {action}
  </Stack>
);
