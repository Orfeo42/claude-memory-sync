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

type Props = {
  id: string;
  log: string;
};

export const EntryList = ({ id, log }: Props): JSX.Element => {
  const [pages, setPages] = useState(1);
  const state = useLoad(
    async (signal) => {
      const query = { log, limit: PAGE_SIZE };
      let batch = await listExtractEntries(id, { ...query, offset: 0 }, signal);
      const entries = [...batch.entries];
      for (let page = 1; page < pages && entries.length < batch.total; page += 1) {
        batch = await listExtractEntries(id, { ...query, offset: entries.length }, signal);
        entries.push(...batch.entries);
      }
      return { entries, total: batch.total };
    },
    [id, log],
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
            <EntryItem key={String(index)} entry={entry} />
          ))}
        </Stack>
      )}
      {entries.length > 0 && (
        <Text c="dimmed" role="status">
          {String(entries.length)} of {String(total)} entries
        </Text>
      )}
      {entries.length < total && (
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
