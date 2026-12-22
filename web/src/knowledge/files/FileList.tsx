import { Button, Group, Loader, Pagination, Stack, Text } from "@mantine/core";
import { IconFileSearch } from "@tabler/icons-react";
import type { JSX } from "react";
import type { SearchResult } from "../../types";
import { EmptyState } from "../../ui/EmptyState";
import { ErrorState } from "../../ui/ErrorState";
import { Loading } from "../../ui/Loading";
import type { LoadState } from "../../ui/useLoad";
import { FileRow } from "./FileRow";
import classes from "./files.module.css";
import { PAGE_SIZE } from "./filters";

const ICON_SIZE = 28;
const LOADING_LINES = 8;

type Props = {
  list: LoadState<SearchResult>;
  page: number;
  onPage: (page: number) => void;
  onClear: () => void;
};

export const FileList = ({ list, page, onPage, onClear }: Props): JSX.Element => {
  if (list.status === "loading") {
    return <Loading lines={LOADING_LINES} />;
  }
  if (list.status === "error") {
    return <ErrorState message={list.message} onRetry={list.retry} />;
  }
  const { total, nodes } = list.data;
  if (nodes.length === 0) {
    return (
      <EmptyState
        icon={<IconFileSearch size={ICON_SIZE} />}
        title="No files found"
        text="No file matches these filters."
        action={
          <Button variant="default" onClick={onClear}>
            Clear filters
          </Button>
        }
      />
    );
  }
  const first = (page - 1) * PAGE_SIZE + 1;

  return (
    <Stack gap="sm" aria-busy={list.reloading}>
      <Group gap="sm">
        <Text c="dimmed" role="status">
          {`${String(first)}–${String(first + nodes.length - 1)} of ${String(total)}`}
        </Text>
        {list.reloading ? <Loader size="sm" aria-label="Updating" /> : null}
      </Group>
      <ul className={classes.list} aria-label="Files">
        {nodes.map((node) => (
          <FileRow key={node.id} node={node} />
        ))}
      </ul>
      {total > PAGE_SIZE ? (
        <Pagination
          total={Math.ceil(total / PAGE_SIZE)}
          value={page}
          onChange={onPage}
          getControlProps={(control) => ({ "aria-label": `${control} page` })}
        />
      ) : null}
    </Stack>
  );
};
