import { Stack } from "@mantine/core";
import { useDebouncedValue } from "@mantine/hooks";
import { useState } from "react";
import type { JSX } from "react";
import { searchGraph } from "../../api";
import { PageHeader } from "../../ui/PageHeader";
import { ReloadAlert } from "../../ui/ReloadAlert";
import { useLoad } from "../../ui/useLoad";
import { FileList } from "./FileList";
import { FileView } from "./FileView";
import { FilterBar } from "./FilterBar";
import { INITIAL_FILTERS, toQuery } from "./filters";
import type { Filters } from "./filters";

const SEARCH_DEBOUNCE_MS = 250;

type Props = {
  path: string | null;
};

export const FilesPage = ({ path }: Props): JSX.Element => {
  const [filters, setFilters] = useState<Filters>(INITIAL_FILTERS);
  const [page, setPage] = useState(1);
  const [text] = useDebouncedValue(filters.text, SEARCH_DEBOUNCE_MS);
  const list = useLoad(
    (signal) => searchGraph(toQuery({ ...filters, text }, page), signal),
    [text, filters.project, filters.kinds, filters.orphans, filters.broken, filters.sort, page],
  );

  if (path !== null) {
    return (
      <FileView
        key={path}
        path={path}
        onSaved={() => {
          if (list.status === "ready") {
            list.reload();
          }
        }}
      />
    );
  }

  return (
    <Stack gap="md">
      <PageHeader title="Files" description="Rules, skills, agents, instructions, notes and topics." />
      <FilterBar
        filters={filters}
        projects={list.status === "ready" ? list.data.projects : []}
        onChange={(changes) => {
          setFilters((current) => ({ ...current, ...changes }));
          setPage(1);
        }}
      />
      {list.status === "ready" ? (
        <ReloadAlert error={list.reloadError} onRetry={list.reload} />
      ) : null}
      <FileList
        list={list}
        page={page}
        onPage={setPage}
        onClear={() => {
          setFilters(INITIAL_FILTERS);
          setPage(1);
        }}
      />
    </Stack>
  );
};
