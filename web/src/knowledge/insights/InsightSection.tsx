import { Badge, Button, Card, Group, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import type { JSX, ReactElement } from "react";
import classes from "./Insights.module.css";

const COLLAPSED_ROWS = 10;

type Props = {
  title: string;
  count: number;
  why: string;
  emptyText: string;
  rows: readonly ReactElement[];
};

export const InsightSection = ({ title, count, why, emptyText, rows }: Props): JSX.Element => {
  const [expanded, setExpanded] = useState(false);
  const visible = expanded ? rows : rows.slice(0, COLLAPSED_ROWS);

  return (
    <Card component="section" aria-label={title} withBorder padding="md">
      <Stack gap="sm">
        <Group gap="sm">
          <Title order={3}>{title}</Title>
          <Badge variant="light" size="lg">
            {count}
          </Badge>
        </Group>
        <Text c="dimmed">{why}</Text>
        {rows.length === 0 ? (
          <Text>{emptyText}</Text>
        ) : (
          <ul className={classes.rows}>{visible}</ul>
        )}
        {rows.length > COLLAPSED_ROWS && (
          <Button
            variant="subtle"
            aria-expanded={expanded}
            onClick={() => {
              setExpanded(!expanded);
            }}
          >
            {expanded ? "Show fewer" : `Show all ${String(rows.length)}`}
          </Button>
        )}
      </Stack>
    </Card>
  );
};
