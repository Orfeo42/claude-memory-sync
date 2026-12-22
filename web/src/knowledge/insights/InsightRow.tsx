import { Anchor, Group, Stack, Text } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import { hrefFor } from "../../route";
import classes from "./Insights.module.css";

type Props = {
  id: string;
  name: string;
  detail: string;
  indent?: number;
  children?: ReactNode;
};

export const InsightRow = ({ id, name, detail, indent = 0, children }: Props): JSX.Element => (
  <li className={classes.row}>
    <Stack gap={2} pl={indent} className={classes.text}>
      <Text fw={600}>{name}</Text>
      <Text size="sm" c="dimmed">
        {detail}
      </Text>
      {children}
    </Stack>
    <Group gap="md" wrap="nowrap">
      <Anchor
        href={hrefFor({ section: "knowledge", page: "files", path: id })}
        aria-label={`Open ${name} in Files`}
      >
        Files
      </Anchor>
      <Anchor
        href={hrefFor({ section: "knowledge", page: "network", id })}
        aria-label={`Show ${name} in Network`}
      >
        Network
      </Anchor>
    </Group>
  </li>
);
