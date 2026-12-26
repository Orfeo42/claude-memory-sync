import { useEffect, useState } from "react";
import type { JSX } from "react";
import { blockRoute } from "../route";
import type { Question, Section } from "../route";
import { isLeavingSaved } from "../session";
import { DiscardModal } from "./DiscardModal";

type Props = {
  unsaved: boolean;
  within?: Section;
};

export const LeaveGuard = ({ unsaved, within }: Props): JSX.Element | null => {
  const [question, setQuestion] = useState<Question | null>(null);

  useEffect(() => {
    if (!unsaved) {
      return undefined;
    }
    const warn = (event: BeforeUnloadEvent): void => {
      if (!isLeavingSaved()) {
        event.preventDefault();
      }
    };
    window.addEventListener("beforeunload", warn);
    const release = blockRoute({
      within: within ?? null,
      ask: setQuestion,
      withdraw: () => {
        setQuestion(null);
      },
    });
    return () => {
      window.removeEventListener("beforeunload", warn);
      setQuestion(null);
      release();
    };
  }, [unsaved, within]);

  if (question === null) {
    return null;
  }
  return (
    <DiscardModal
      onKeep={() => {
        setQuestion(null);
        question.keep();
      }}
      onDiscard={() => {
        setQuestion(null);
        question.discard();
      }}
    />
  );
};
