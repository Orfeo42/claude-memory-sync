import { Code, Text } from "@mantine/core";
import type { JSX } from "react";
import { ApiError, getLibraryFile } from "../api";
import type { LibraryContent } from "../types";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { useLoad } from "../ui/useLoad";
import classes from "./Inbox.module.css";

const HTTP_NOT_FOUND = 404;

type Props = {
  path: string;
};

export const RemovedFile = ({ path }: Props): JSX.Element => {
  const state = useLoad(
    async (signal): Promise<LibraryContent | null> => {
      try {
        return await getLibraryFile(path, signal);
      } catch (error: unknown) {
        if (error instanceof ApiError && error.status === HTTP_NOT_FOUND) {
          return null;
        }
        throw error;
      }
    },
    [path],
  );

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }
  if (state.data === null) {
    return <Text>The file no longer exists.</Text>;
  }
  return (
    <Code block fz="sm" w="100%" className={classes.source}>
      {state.data.content}
    </Code>
  );
};
