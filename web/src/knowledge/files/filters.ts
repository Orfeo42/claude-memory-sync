import type { NodeKind, SearchQuery, SearchSort } from "../../types";

export const PAGE_SIZE = 50;

export type Filters = {
  text: string;
  project: string | null;
  kinds: NodeKind[];
  orphans: boolean;
  broken: boolean;
  sort: SearchSort;
};

export const INITIAL_FILTERS: Filters = {
  text: "",
  project: null,
  kinds: [],
  orphans: false,
  broken: false,
  sort: "updated",
};

export const toQuery = (filters: Filters, page: number): SearchQuery => ({
  ...(filters.text.trim() === "" ? {} : { text: filters.text.trim() }),
  ...(filters.project === null ? {} : { project: filters.project }),
  ...(filters.kinds.length === 0 ? {} : { kinds: filters.kinds }),
  ...(filters.orphans ? { orphans: true } : {}),
  ...(filters.broken ? { broken: true } : {}),
  sort: filters.sort,
  limit: PAGE_SIZE,
  offset: (page - 1) * PAGE_SIZE,
});
