import { useEffect, useState } from "react";
import type { JSX } from "react";
import { blockRoute } from "../route";
import { DiscardModal } from "./DiscardModal";

type Props = {
  unsaved: boolean;
};

export const LeaveGuard = ({ unsaved }: Props): JSX.Element | null => {
  const [pending, setPending] = useState<{ leave: () => void } | null>(null);

  useEffect(() => {
    if (!unsaved) {
      return undefined;
    }
    const warn = (event: BeforeUnloadEvent): void => {
      event.preventDefault();
    };
    window.addEventListener("beforeunload", warn);
    const release = blockRoute((leave) => {
      setPending({ leave });
    });
    return () => {
      window.removeEventListener("beforeunload", warn);
      release();
      setPending(null);
    };
  }, [unsaved]);

  if (pending === null) {
    return null;
  }
  return (
    <DiscardModal
      onKeep={() => {
        setPending(null);
      }}
      onDiscard={() => {
        setPending(null);
        pending.leave();
      }}
    />
  );
};
