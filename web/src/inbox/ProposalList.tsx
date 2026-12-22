import { Anchor, Badge, Group, Paper, Stack, Text } from "@mantine/core";
import type { JSX, KeyboardEvent } from "react";
import { hrefFor } from "../route";
import type { Proposal } from "../types";
import { RelativeTime } from "../ui/RelativeTime";
import { StatusBadge } from "../ui/StatusBadge";
import classes from "./Inbox.module.css";
import { displayName } from "./proposal";

const STEPS: Partial<Record<string, number>> = { ArrowDown: 1, ArrowUp: -1 };

type Props = {
  proposals: readonly Proposal[];
  selectedId: string | null;
  onSelect: (id: string) => void;
};

export const ProposalList = ({ proposals, selectedId, onSelect }: Props): JSX.Element => {
  const move = (event: KeyboardEvent<HTMLElement>): void => {
    const step = STEPS[event.key];
    if (step === undefined) {
      return;
    }
    event.preventDefault();
    const current = proposals.findIndex((proposal) => proposal.id === selectedId);
    const position = Math.min(Math.max(current + step, 0), proposals.length - 1);
    const next = proposals[position];
    if (next !== undefined) {
      event.currentTarget.querySelectorAll("a")[position]?.focus();
      onSelect(next.id);
    }
  };

  return (
    <Stack component="ul" gap="xs" className={classes.items} aria-label="Proposals" onKeyDown={move}>
      {proposals.map((proposal) => {
        const files = proposal.files ?? [];
        const deleted = files.filter((file) => file.delete === true).length;
        const selected = proposal.id === selectedId;
        return (
          <Paper
            component="li"
            key={proposal.id}
            withBorder
            p="sm"
            className={classes.item}
            data-selected={selected || undefined}
          >
            <Stack gap={6}>
              <Anchor
                href={hrefFor({ section: "inbox", id: proposal.id })}
                className={classes.link}
                aria-current={selected ? "true" : undefined}
                fw={600}
              >
                {displayName(proposal.name)}
              </Anchor>
              <Group gap="xs">
                <StatusBadge status={proposal.status} />
                <Badge variant="outline">{proposal.kind}</Badge>
              </Group>
              <Text size="sm" c="dimmed">
                <span className={classes.raised}>
                  <RelativeTime value={proposal.created_at} />
                </span>
                {` · ${String(files.length)} ${files.length === 1 ? "file" : "files"}`}
                {deleted > 0 ? `, ${String(deleted)} deleted` : ""}
              </Text>
              {proposal.reason !== undefined && proposal.reason !== "" && (
                <Text size="sm" lineClamp={2} title={proposal.reason}>
                  {proposal.reason}
                </Text>
              )}
              {typeof proposal.error === "string" && (
                <Text size="sm" c="var(--mantine-color-error)" lineClamp={2}>
                  {proposal.error}
                </Text>
              )}
            </Stack>
          </Paper>
        );
      })}
    </Stack>
  );
};
