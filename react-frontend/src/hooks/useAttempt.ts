import { useCallback, useState } from 'react';
import { attempt } from '@/utils/toast.utils';

/** `attempt`, with whether one is running. */
export function useAttempt() {
  const [busy, setBusy] = useState(false);
  const run = useCallback<typeof attempt>(async (...change) => {
    setBusy(true);
    const worked = await attempt(...change);
    setBusy(false);
    return worked;
  }, []);
  return [busy, run] as const;
}
