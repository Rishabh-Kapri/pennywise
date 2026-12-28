import { useCallback } from 'react';
import { apiClient } from '../../utils/api';
import { useLoaded } from '../../utils/useLoaded';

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
  // a new balance can mean new money moved in, which the values are measured against
  const load = useCallback(
    () => apiClient.get<AssetValue[]>(`accounts/${accountId}/valuations`),
    [accountId, balance]
  );
  const { data: values, busy, error, reload, run } = useLoaded(load, () => 'Could not load the values.');

  /** A null value removes the one on that date. */
  const save = (asOf: string, value: number | null) =>
    run(async () => {
      await apiClient.put(`accounts/${accountId}/valuations`, { asOf, value });
      onSaved();
    }, 'Could not save the value.');

  return { values, busy, error, save, retry: reload };
}
