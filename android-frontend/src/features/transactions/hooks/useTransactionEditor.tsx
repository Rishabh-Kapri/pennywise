import { useCallback, useState } from 'react';
import { Alert } from 'react-native';
import { apiClient } from '../../../utils/api';
import { errorText } from '../../../utils/errors';
import { TransactionEditor } from '../components/TransactionEditor';
import { createDraft, type TxnDraft } from '../transactionDraft';
import type { Transaction } from '../types';

/** Opens the transaction editor over a screen; `editor` goes at the end of the screen's tree. */
export function useTransactionEditor(onSaved: () => void) {
  const [draft, setDraft] = useState<TxnDraft | null>(null);
  // bumps per open so the editor always mounts fresh (no picker left open)
  const [editorKey, setEditorKey] = useState(0);

  const openDraft = useCallback((next: TxnDraft) => {
    setEditorKey((key) => key + 1);
    setDraft(next);
  }, []);

  const openById = useCallback(
    async (id: string) => {
      try {
        const { data } = await apiClient.get<{ data: Transaction[] }>(`transactions/normalized?id=${id}&limit=1`);
        if (!data?.[0]) throw new Error('It may have been deleted.');
        openDraft(createDraft(data[0]));
      } catch (err) {
        Alert.alert("Couldn't open that transaction", errorText(err));
      }
    },
    [openDraft]
  );

  const editor = draft ? (
    <TransactionEditor
      key={editorKey}
      initialDraft={draft}
      onClose={() => setDraft(null)}
      onSaved={() => {
        setDraft(null);
        onSaved();
      }}
    />
  ) : null;

  return { openDraft, openById, editor, editing: draft !== null };
}
