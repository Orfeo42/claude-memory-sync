import { Button, Stack, Text } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { listExtractEntries } from "../api";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useLoad } from "../ui/useLoad";
import { EntryItem } from "./EntryItem";

const PAGE_SIZE = 100;
const CONTEXT_BEFORE = 5;

type Props = {
  id: string;
  log: string;
  mark: number | null;
};

export const EntryList = ({ id, log, mark }: Props): JSX.Element => {
  const [pages, setPages] = useState(1);
  const start = mark === null ? 0 : Math.max(0, mark - CONTEXT_BEFORE);
  const state = useLoad(
    async (signal) => {
      const query = { log, limit: PAGE_SIZE };
      let batch = await listExtractEntries(id, { ...query, offset: start }, signal);
      const entries = [...batch.entries];
      for (let page = 1; page < pages && start + entries.length < batch.total; page += 1) {
        batch = await listExtractEntries(id, { ...query, offset: start + entries.length }, signal);
        entries.push(...batch.entries);
      }
      return { entries, total: batch.total };
    },
    [id, log, start],
  );

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }

  const { entries, total } = state.data;

  return (
    <Stack gap="sm">
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      {entries.length === 0 && <Text c="dimmed">No entries.</Text>}
      {entries.length > 0 && (
        <Stack gap="xs" component="ol" m={0} p={0}>
          {entries.map((entry, index) => (
            <EntryItem key={String(index)} entry={entry} marked={start + index === mark} />
          ))}
        </Stack>
      )}
      {entries.length > 0 && (
        <Text c="dimmed" role="status">
          {start === 0
            ? `${String(entries.length)} of ${String(total)} entries`
            : `entries ${String(start + 1)} to ${String(start + entries.length)} of ${String(total)}`}
        </Text>
      )}
      {start + entries.length < total && (
        <Button
          variant="default"
          loading={state.reloading}
          style={{ alignSelf: "flex-start" }}
          onClick={() => {
            setPages(pages + 1);
            state.reload();
          }}
        >
          Load more
        </Button>
      )}
    </Stack>
  );
};
