import {
  Button,
  Group,
  SegmentedControl,
  Text,
  UnstyledButton,
} from "@mantine/core";
import { IconChevronDown, IconChevronUp } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import type { SizeBy } from "./buildGraph";
import type { ColorBy, LegendEntry } from "./palette";
import classes from "./Network.module.css";

const WIDE_QUERY = "(min-width: 62em)";

type Props = {
  entries: readonly LegendEntry[];
  highlight: string | null;
  colorBy: ColorBy;
  sizeBy: SizeBy;
  onHighlight: (key: string | null) => void;
  onColorBy: (colorBy: ColorBy) => void;
  onSizeBy: (sizeBy: SizeBy) => void;
};

export const NetworkLegend = ({
  entries,
  highlight,
  colorBy,
  sizeBy,
  onHighlight,
  onColorBy,
  onSizeBy,
}: Props): JSX.Element => {
  const [open, setOpen] = useState(() => window.matchMedia(WIDE_QUERY).matches);

  return (
    <Group gap="sm" align="center" className={classes.legend}>
      <Button
        variant="subtle"
        size="compact-md"
        rightSection={open ? <IconChevronUp size={16} aria-hidden /> : <IconChevronDown size={16} aria-hidden />}
        aria-expanded={open}
        onClick={() => {
          setOpen(!open);
        }}
      >
        Legend
      </Button>
      {open && (
        <>
          <Group gap="xs" wrap="nowrap">
            <Text size="sm">Colour</Text>
            <SegmentedControl
              aria-label="Colour by"
              size="sm"
              data={[
                { value: "project", label: "Project" },
                { value: "kind", label: "Kind" },
              ]}
              value={colorBy}
              onChange={(value) => {
                onColorBy(value === "kind" ? "kind" : "project");
              }}
            />
          </Group>
          <Group gap="xs" wrap="nowrap">
            <Text size="sm">Size</Text>
            <SegmentedControl
              aria-label="Size by"
              size="sm"
              data={[
                { value: "connections", label: "Links" },
                { value: "uses", label: "Uses" },
              ]}
              value={sizeBy}
              onChange={(value) => {
                onSizeBy(value === "uses" ? "uses" : "connections");
              }}
            />
          </Group>
          <Group gap={4} component="ul" className={classes.entries}>
            {entries.map((entry) => (
              <li key={entry.key}>
                <UnstyledButton
                  className={classes.entry}
                  aria-pressed={highlight === entry.key}
                  onClick={() => {
                    onHighlight(highlight === entry.key ? null : entry.key);
                  }}
                >
                  <span
                    aria-hidden
                    className={entry.isTopic ? classes.diamond : classes.dot}
                    style={{ background: `var(--mantine-color-${entry.color}-6)` }}
                  />
                  <Text size="sm" component="span">
                    {entry.label}
                  </Text>
                </UnstyledButton>
              </li>
            ))}
          </Group>
        </>
      )}
    </Group>
  );
};
