import type { SyncAccess } from "../../types";

export const isActive = (access: SyncAccess | null): access is SyncAccess =>
  access !== null && access.revoked_at === null;

export const replaceMessage = (machine: string): string =>
  `Issue a new token for ${machine}? The current token stops working at once, so the machine cannot sync until you set the new one.`;
