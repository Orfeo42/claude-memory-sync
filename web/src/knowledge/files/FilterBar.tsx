import { Chip, Group, Select, Stack, Switch, TextInput } from "@mantine/core";
import { useHotkeys } from "@mantine/hooks";
import { IconSearch } from "@tabler/icons-react";
import { useRef } from "react";
import type { JSX } from "react";
import { projectLabel } from "../../graphStyle";
import { isNodeKind } from "../../types";
import type { Filters } from "./filters";
import { FILTER_KINDS, KIND_LABELS, SORT_OPTIONS } from "./labels";

const ICON_SIZE = 18;

type Props = {
  filters: Filters;
  projects: readonly string[];
  onChange: (changes: Partial<Filters>) => void;
};

export const FilterBar = ({ filters, projects, onChange }: Props): JSX.Element => {
  const search = useRef<HTMLInputElement>(null);
  useHotkeys([["/", () => search.current?.focus()]]);

  return (
    <Stack gap="sm">
      <Group gap="sm" align="flex-end">
        <TextInput
          ref={search}
          label="Search"
          placeholder="Name, description or path (press /)"
          maxLength={200}
          leftSection={<IconSearch size={ICON_SIZE} aria-hidden />}
          value={filters.text}
          onChange={(event) => {
            onChange({ text: event.currentTarget.value });
          }}
          flex="2 1 18rem"
        />
        <Select
          label="Project"
          placeholder="All projects"
          clearable
          searchable
          data={projects.map((key) => ({ value: key, label: projectLabel(key) }))}
          value={filters.project}
          onChange={(project) => {
            onChange({ project });
          }}
          flex="1 1 14rem"
        />
        <Select
          label="Sort by"
          allowDeselect={false}
          data={[...SORT_OPTIONS]}
          value={filters.sort}
          onChange={(value) => {
            const sort = SORT_OPTIONS.find((option) => option.value === value);
            if (sort !== undefined) {
              onChange({ sort: sort.value });
            }
          }}
          flex="1 1 10rem"
        />
      </Group>
      <Group gap="md">
        <Chip.Group
          multiple
          value={filters.kinds}
          onChange={(values: string[]) => {
            onChange({ kinds: values.filter(isNodeKind) });
          }}
        >
          <Group gap="xs" role="group" aria-label="Kind">
            {FILTER_KINDS.map((kind) => (
              <Chip key={kind} value={kind} variant="light" size="md">
                {KIND_LABELS[kind]}
              </Chip>
            ))}
          </Group>
        </Chip.Group>
        <Switch
          size="md"
          label="No links"
          checked={filters.orphans}
          onChange={(event) => {
            onChange({ orphans: event.currentTarget.checked });
          }}
        />
        <Switch
          size="md"
          label="Broken links"
          checked={filters.broken}
          onChange={(event) => {
            onChange({ broken: event.currentTarget.checked });
          }}
        />
      </Group>
    </Stack>
  );
};
