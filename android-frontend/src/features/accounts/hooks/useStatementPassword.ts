import { useEffect, useState } from 'react';
import { ToastAndroid } from 'react-native';
import { apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';

/** The password that opens an account's statement PDFs. The API only says whether one is saved. */
export function useStatementPassword(accountId?: string) {
  const [password, setPassword] = useState('');
  const [hasPassword, setHasPassword] = useState(false);
  const [removing, setRemoving] = useState(false);

  useEffect(() => {
    if (!accountId) return;
    let live = true;
    apiClient
      .get<{ accountIds: string[] }>('statements/passwords')
      .then((res) => live && setHasPassword((res.accountIds ?? []).includes(accountId)))
      .catch(() => live && setHasPassword(false));
    return () => {
      live = false;
    };
  }, [accountId]);

  /** The account is already saved by now, so a failure only shows a toast. */
  const save = async (savedAccountId: string) => {
    if (!password && !removing) return;
    try {
      await apiClient.put(`statements/passwords/${savedAccountId}`, { password: removing ? '' : password });
    } catch (err) {
      ToastAndroid.show(`The statement password wasn't saved: ${errorMessage(err, 'try again')}`, ToastAndroid.LONG);
    }
  };

  return { password, setPassword, hasPassword, removing, setRemoving, save };
}
