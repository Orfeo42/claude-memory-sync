import type { Dispatch, JSX, SetStateAction } from "react";
import { getProposal } from "../api";
import type { Model } from "../types";
import { ErrorState } from "../ui/ErrorState";
import { Loading } from "../ui/Loading";
import { ReloadAlert } from "../ui/ReloadAlert";
import { useAutoReload } from "../ui/useAutoReload";
import { useLoad } from "../ui/useLoad";
import type { Chats } from "./Discussion";
import { isRunning, POLL_MS } from "./proposal";
import { ProposalDetail } from "./ProposalDetail";

type Props = {
  id: string;
  chats: Chats;
  setChats: Dispatch<SetStateAction<Chats>>;
  model: Model;
  onModelChange: (model: Model) => void;
  onDecided: (id: string) => void;
  onChanged: () => void;
};

export const ProposalView = ({
  id,
  chats,
  setChats,
  model,
  onModelChange,
  onDecided,
  onChanged,
}: Props): JSX.Element => {
  const state = useLoad((signal) => getProposal(id, signal), [id]);
  const running = state.status === "ready" && isRunning(state.data.proposal);
  const reload = state.status === "ready" ? state.reload : null;
  const reloading = state.status === "ready" && state.reloading;

  useAutoReload(running && !reloading ? reload : null, POLL_MS);

  if (state.status === "loading") {
    return <Loading />;
  }
  if (state.status === "error") {
    return <ErrorState message={state.message} onRetry={state.retry} />;
  }
  return (
    <>
      <ReloadAlert error={state.reloadError} onRetry={state.reload} />
      <ProposalDetail
        detail={state.data}
        chats={chats}
        setChats={setChats}
        model={model}
        onModelChange={onModelChange}
        onDecided={onDecided}
        onChanged={() => {
          state.reload();
          onChanged();
        }}
      />
    </>
  );
};
