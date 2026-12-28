import { useState } from 'react';
import { attempt } from '@/utils';

/** `attempt` for one entry of a list, with the id of the one being changed. */
export function useBusyId() {
  const [busyId, setBusyId] = useState<string | null>(null);
  const run = async (id: string, failed: string, change: () => Promise<void>) => {
    setBusyId(id);
    await attempt(failed, change);
    setBusyId(null);
  };
  return [busyId, run] as const;
}
