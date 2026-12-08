import type { JSX } from "react";
import {
  BROKEN_COLOR,
  EDGE_COLORS,
  INFERRED_EDGE_COLOR,
  KIND_COLORS,
  ORPHAN_COLOR,
  PROMOTION_COLOR,
} from "./graphStyle";
import { NODE_KINDS } from "./types";

const ENTRIES: readonly { label: string; color: string }[] = [
  ...NODE_KINDS.map((kind) => ({ label: kind, color: KIND_COLORS[kind] })),
  { label: "has broken links", color: BROKEN_COLOR },
  { label: "orphan", color: ORPHAN_COLOR },
  { label: "promotion candidate", color: PROMOTION_COLOR },
  { label: "link edge", color: EDGE_COLORS.link },
  { label: "index edge", color: EDGE_COLORS.index },
  { label: "topic edge", color: EDGE_COLORS.topic },
  { label: "parent edge", color: EDGE_COLORS.parent },
  { label: "related edge", color: EDGE_COLORS.related },
  { label: "project edge (shown on selection)", color: EDGE_COLORS.project },
  { label: "inferred edge", color: INFERRED_EDGE_COLOR },
];

export const GraphLegend = (): JSX.Element => (
  <>
    <p className="hint graph-reading">centre = most general, outward = more specific</p>
    <ul className="graph-legend" aria-label="Legend">
      {ENTRIES.map((entry) => (
        <li key={entry.label}>
          <span className="swatch" style={{ background: entry.color }} />
          {entry.label}
        </li>
      ))}
    </ul>
  </>
);
