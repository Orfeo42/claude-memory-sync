import type { JSX } from "react";
import { getHabitSuggestion } from "../api";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useLoad } from "../ui/useLoad";
import { SuggestionDetail } from "./SuggestionDetail";

type Props = {
  id: string;
  onDecided: (id: string) => void;
  onChanged: () => void;
};

export const SuggestionView = ({ id, onDecided, onChanged }: Props): JSX.Element => {
  const state = useLoad((signal) => getHabitSuggestion(id, signal), [id]);

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }
  return (
    <>
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      <SuggestionDetail
        detail={state.data}
        onDecided={onDecided}
        onChanged={() => {
          state.reload();
          onChanged();
        }}
      />
    </>
  );
};
