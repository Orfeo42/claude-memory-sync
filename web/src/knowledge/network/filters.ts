import type { GraphFilter } from "../../api";
import type { EdgeKind, NodeKind } from "../../types";

export type Filter = {
  project: string;
  kind: NodeKind | "";
  edgeKinds: EdgeKind[];
  orphans: boolean;
  broken: boolean;
};

export const EMPTY_FILTER: Filter = {
  project: "",
  kind: "",
  edgeKinds: [],
  orphans: false,
  broken: false,
};

export const isFiltered = (filter: Filter): boolean =>
  filter.project !== "" ||
  filter.kind !== "" ||
  filter.edgeKinds.length > 0 ||
  filter.orphans ||
  filter.broken;

export const toGraphFilter = (filter: Filter): GraphFilter => ({
  project: filter.project,
  kind: filter.kind,
  type: "",
  orphans: filter.orphans,
  broken: filter.broken,
  projects: false,
  edgeKinds: filter.edgeKinds,
});
