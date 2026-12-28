import { useState } from 'react';
import { Alert } from 'react-native';
import { errorText } from './errors';

/**
 * Runs one action at a time for a screen: `busy` while it runs, an alert titled
 * `failTitle` if it throws. Resolves to whether it worked.
 */
export function useAlertedAction(describe: (err: unknown) => string = errorText) {
  const [busy, setBusy] = useState(false);

  const run = async (action: () => Promise<unknown>, failTitle: string) => {
    setBusy(true);
    try {
      await action();
      return true;
    } catch (err) {
      Alert.alert(failTitle, describe(err));
      return false;
    } finally {
      setBusy(false);
    }
  };

  return { busy, run };
}
