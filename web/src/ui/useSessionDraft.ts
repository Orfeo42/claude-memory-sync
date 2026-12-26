import { useEffect, useEffectEvent } from "react";
import { registerDraft, takeDraft } from "../session";

export const useSessionDraft = (
  name: string,
  value: unknown,
  restore: (stored: unknown) => void,
  ready = true,
): void => {
  useEffect(() => registerDraft(name, value), [name, value]);

  const restoreStored = useEffectEvent(restore);

  useEffect(() => {
    if (!ready) {
      return;
    }
    const stored = takeDraft(name);
    if (stored !== undefined) {
      restoreStored(stored);
    }
  }, [name, ready]);
};
