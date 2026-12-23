import { Group, MultiSelect, Select, Switch } from "@mantine/core";
import type { JSX } from "react";
import type { EdgeKind, NodeKind } from "../../types";
import type { Filter } from "./filters";
import { projectLabel } from "../../ui/names";
import { EDGE_LABELS, KIND_LABELS } from "./labels";

const KINDS: readonly NodeKind[] = ["memory", "rule", "skill", "agent", "instructions", "topic"];
const EDGES: readonly EdgeKind[] = ["link", "related", "parent", "topic"];
const HALF = "calc(50% - var(--mantine-spacing-sm) / 2)";

type Props = {
  filter: Filter;
  projects: readonly string[];
  disabled: boolean;
  onChange: (filter: Filter) => void;
};

export const NetworkFilters = ({ filter, projects, disabled, onChange }: Props): JSX.Element => (
  <Group gap="sm" align="center">
    <Select
      aria-label="Project"
      placeholder="All projects"
      data={projects.map((project) => ({ value: project, label: projectLabel(project) }))}
      value={filter.project === "" ? null : filter.project}
      onChange={(value) => {
        onChange({ ...filter, project: value ?? "" });
      }}
      clearable
      searchable
      disabled={disabled}
      w={{ base: HALF, xs: 260 }}
    />
    <MultiSelect
      aria-label="Kind"
      placeholder={filter.kinds.length === 0 ? "All kinds" : ""}
      data={KINDS.map((kind) => ({ value: kind, label: KIND_LABELS[kind] }))}
      value={filter.kinds}
      onChange={(values) => {
        onChange({ ...filter, kinds: KINDS.filter((kind) => values.includes(kind)) });
      }}
      clearable
      disabled={disabled}
      w={{ base: HALF, xs: 220 }}
    />
    <MultiSelect
      aria-label="Connections"
      placeholder={filter.edgeKinds.length === 0 ? "All connections" : ""}
      data={EDGES.map((kind) => ({ value: kind, label: EDGE_LABELS[kind] }))}
      value={filter.edgeKinds}
      onChange={(values) => {
        onChange({ ...filter, edgeKinds: EDGES.filter((kind) => values.includes(kind)) });
      }}
      clearable
      disabled={disabled}
      w={{ base: "100%", xs: 260 }}
    />
    <Switch
      size="md"
      label="Only without links"
      checked={filter.orphans}
      disabled={disabled}
      onChange={(event) => {
        onChange({ ...filter, orphans: event.currentTarget.checked });
      }}
    />
    <Switch
      size="md"
      label="Only broken"
      checked={filter.broken}
      disabled={disabled}
      onChange={(event) => {
        onChange({ ...filter, broken: event.currentTarget.checked });
      }}
    />
  </Group>
);
