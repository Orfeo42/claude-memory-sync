import { Text } from "@mantine/core";
import type { JSX } from "react";
import { getChange } from "../api";
import { Diff } from "../ui/Diff";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { useLoad } from "../ui/useLoad";

type Props = {
  id: string;
};

export const ChangeDiff = ({ id }: Props): JSX.Element => {
  const state = useLoad((signal) => getChange(id, signal), [id]);
  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }
  return state.data.diff === "" ? (
    <Text c="dimmed">No diff available</Text>
  ) : (
    <Diff text={state.data.diff} />
  );
};
