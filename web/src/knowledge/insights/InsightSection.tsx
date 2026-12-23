import { Badge, Button, Card, Group, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import type { JSX, ReactElement } from "react";
import classes from "./Insights.module.css";

const COLLAPSED_ROWS = 10;

type Props = {
  title: string;
  count?: number;
  grouped?: boolean;
  why: string;
  emptyText: string;
  rows: readonly ReactElement[];
};

export const InsightSection = ({
  title,
  count,
  grouped = false,
  why,
  emptyText,
  rows,
}: Props): JSX.Element => {
  const [expanded, setExpanded] = useState(false);
  const capped = !grouped && count !== undefined && rows.length > 0 && count > rows.length;
  const visible = expanded ? rows : rows.slice(0, COLLAPSED_ROWS);

  return (
    <Card component="section" aria-label={title} withBorder padding="md">
      <Stack gap="sm">
        <Group gap="sm">
          <Title order={3}>{title}</Title>
          {count !== undefined && (
            <Badge variant="light" size="lg">
              {count}
            </Badge>
          )}
        </Group>
        <Text c="dimmed">{why}</Text>
        {capped && (
          <Text>
            First {rows.length} of {count}
          </Text>
        )}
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
            {expanded ? "Show fewer" : `Show ${capped ? "first" : "all"} ${String(rows.length)}`}
          </Button>
        )}
      </Stack>
    </Card>
  );
};
