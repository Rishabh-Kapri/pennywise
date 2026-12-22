import { useEffect, useState } from 'react';
import { apiClient } from '../../utils/api';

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
  const [values, setValues] = useState<AssetValue[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  useEffect(() => {
    let live = true;
    apiClient
      .get<AssetValue[]>(`accounts/${accountId}/valuations`)
      .then((list) => {
        if (!live) return;
        setValues(list);
        setError('');
      })
      .catch(() => {
        if (live) setError('Could not load the values.');
      });
    return () => {
      live = false;
    };
  }, [accountId, balance, reload]);
  /** A null value removes the one on that date. */
  const save = async (asOf: string, value: number | null) => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await apiClient.put(`accounts/${accountId}/valuations`, { asOf, value });
      setReload((v) => v + 1);
      onSaved();
      return true;
    } catch (e) {
      setError(e instanceof Error && e.message ? e.message : 'Could not save the value.');
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { values, busy, error, save, retry: () => setReload((v) => v + 1) };
}
