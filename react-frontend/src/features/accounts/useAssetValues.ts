import { useLoadAndSave } from '@/hooks/useLoadAndSave';
import { apiClient } from '@/utils';

export type AssetValue = {
  asOf: string;
  value: number;
  /** Net money moved in by that day. */
  moneyIn: number;
  /** What the value did since the last one, apart from money moved. */
  change: number;
};

/** An asset's dated values, newest first. `onSaved` reloads the account's current value. */
export function useAssetValues(accountId: string, balance: number, onSaved: () => void) {
  const path = `accounts/${accountId}/valuations`;
  // The list loads again when the balance moves.
  const {
    data: values,
    busy,
    error,
    reload,
    run,
  } = useLoadAndSave(`${path} ${balance}`, () => apiClient.get<AssetValue[]>(path), {
    loadFailed: 'Could not load the values.',
    saveFailed: 'Could not save the value.',
  });
  /** A null value removes the one on that date. */
  const save = async (asOf: string, value: number | null) => {
    const saved = await run(() => apiClient.put(path, { asOf, value }));
    if (saved) onSaved();
    return saved;
  };
  return { values, busy, error, save, retry: reload };
}
