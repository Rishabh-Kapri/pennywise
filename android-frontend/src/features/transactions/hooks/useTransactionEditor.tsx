import { useCallback, useState } from 'react';
import { TransactionEditor } from '../components/TransactionEditor';
import type { TxnDraft } from '../transactionDraft';

/** Opens the transaction editor over a screen; `editor` goes at the end of the screen's tree. */
export function useTransactionEditor(onSaved: () => void) {
  const [draft, setDraft] = useState<TxnDraft | null>(null);
  // bumps per open so the editor always mounts fresh (no picker left open)
  const [editorKey, setEditorKey] = useState(0);

  const openDraft = useCallback((next: TxnDraft) => {
    setEditorKey((key) => key + 1);
    setDraft(next);
  }, []);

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

  return { openDraft, editor, editing: draft !== null };
}
