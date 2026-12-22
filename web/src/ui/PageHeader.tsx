import { Group, Stack, Text, Title } from "@mantine/core";
import type { JSX, ReactNode } from "react";

type Props = {
  title: string;
  description?: string;
  actions?: ReactNode;
};

export const PageHeader = ({ title, description, actions }: Props): JSX.Element => (
  <Group justify="space-between" align="flex-start" mb="lg" gap="md">
    <Stack gap={4}>
      <Title order={2}>{title}</Title>
      {description !== undefined && <Text c="dimmed">{description}</Text>}
    </Stack>
    {actions !== undefined && <Group gap="sm">{actions}</Group>}
  </Group>
);
