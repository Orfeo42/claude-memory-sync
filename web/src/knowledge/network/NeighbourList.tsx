import { Anchor, Stack, Text, Title } from "@mantine/core";
import type { JSX } from "react";
import { hrefFor } from "../../route";
import type { Neighbour } from "../../types";
import { projectLabel } from "../../ui/names";
import { EDGE_LABELS, KIND_LABELS } from "./labels";

type Props = {
  title: string;
  items: readonly Neighbour[];
};

export const NeighbourList = ({ title, items }: Props): JSX.Element => (
  <Stack gap={4} component="section" aria-label={title}>
    <Title order={4}>{title}</Title>
    {items.length === 0 && <Text c="dimmed">None</Text>}
    {items.map((item) => (
      <div key={`${item.id}|${item.edge_kind}`}>
        <Anchor href={hrefFor({ section: "knowledge", page: "network", id: item.id })}>
          {item.name}
        </Anchor>
        <Text size="sm" c="dimmed">
          {KIND_LABELS[item.kind]} · {projectLabel(item.project)} · {EDGE_LABELS[item.edge_kind]}
          {item.provenance === "inferred" ? " · inferred" : ""}
        </Text>
      </div>
    ))}
  </Stack>
);
