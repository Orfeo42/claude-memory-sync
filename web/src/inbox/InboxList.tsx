import { Anchor, Badge, Group, Paper, Stack, Text } from "@mantine/core";
import type { JSX, KeyboardEvent } from "react";
import type { ProposalStatus } from "../types";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import classes from "./Inbox.module.css";

const STEPS: Partial<Record<string, number>> = { ArrowDown: 1, ArrowUp: -1 };

export type InboxItem = {
  id: string;
  href: string;
  name: string;
  status: ProposalStatus;
  kind: string;
  createdAt: string;
  counts: string;
  reason: string;
  error: string | null;
};

type Props = {
  label: string;
  items: readonly InboxItem[];
  selectedId: string | null;
  onSelect: (id: string) => void;
};

export const InboxList = ({ label, items, selectedId, onSelect }: Props): JSX.Element => {
  const move = (event: KeyboardEvent<HTMLElement>): void => {
    const step = STEPS[event.key];
    if (step === undefined) {
      return;
    }
    event.preventDefault();
    const current = items.findIndex((item) => item.id === selectedId);
    const position = Math.min(Math.max(current + step, 0), items.length - 1);
    const next = items[position];
    if (next !== undefined) {
      event.currentTarget.querySelectorAll("a")[position]?.focus();
      onSelect(next.id);
    }
  };

  return (
    <Stack component="ul" gap="xs" className={classes.items} aria-label={label} onKeyDown={move}>
      {items.map((item) => {
        const selected = item.id === selectedId;
        return (
          <Paper
            component="li"
            key={item.id}
            withBorder
            p="sm"
            className={classes.item}
            data-selected={selected || undefined}
          >
            <Stack gap={6}>
              <Anchor
                href={item.href}
                className={classes.link}
                aria-current={selected ? "true" : undefined}
                fw={600}
              >
                {item.name}
              </Anchor>
              <Group gap="xs">
                <StatusBadge status={item.status} />
                <Badge variant="outline">{item.kind}</Badge>
              </Group>
              <Text size="sm" c="dimmed">
                <span className={classes.raised}>
                  <RelativeTime value={item.createdAt} />
                </span>
                {` · ${item.counts}`}
              </Text>
              {item.reason !== "" && (
                <Text size="sm" lineClamp={2} title={item.reason}>
                  {item.reason}
                </Text>
              )}
              {item.error !== null && (
                <Text size="sm" c="var(--mantine-color-error)" lineClamp={2}>
                  {item.error}
                </Text>
              )}
            </Stack>
          </Paper>
        );
      })}
    </Stack>
  );
};
