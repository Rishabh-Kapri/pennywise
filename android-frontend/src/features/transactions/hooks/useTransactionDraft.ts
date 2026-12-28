import { useEffect, useState } from 'react';
import { Alert } from 'react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { evaluateAmount } from '../../../utils/expression';
import { createPayee } from '../../payees/store/payeeSlice';
import { askAboutPayment } from '../../memory/paymentQuestion';
import { isSplit, splitProblem } from '../split';
import {
  createTransaction,
  deleteTransactionById,
  updateTransaction,
  updateTransactionStatus,
  isVersionConflict
} from '../store/transactionSlice';
import { getCurrentCoords } from '../components/TransactionLocationRow';
import { confirmDestructive } from '../../../utils/confirm';
import { errorMessage, errorText } from '../../../utils/errors';
import { toPayload, type TxnDraft } from '../transactionDraft';

/** A failed write in words; a version conflict says what happened and what to do. */
function errorLine(err: unknown, fallback: string): string {
  if (isVersionConflict(err)) {
    return 'This transaction changed on another device or in the pipeline. Close it and open it again to see the latest, then make your change.';
  }
  return errorMessage(err, fallback);
}

export type TransactionForm = ReturnType<typeof useTransactionDraft>;

/** The transaction being written: its fields, what it still needs, and saving, rejecting or deleting it. */
export function useTransactionDraft(initialDraft: TxnDraft, onSaved: () => void) {
  const dispatch = useAppDispatch();
  const selectedBudget = useAppSelector((state) => state.budgets.selectedBudget);
  const [draft, setDraft] = useState(initialDraft);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const update = (patch: Partial<TxnDraft>) => setDraft((current) => ({ ...current, ...patch }));

  // a new transaction picks up the phone's location (removable before save)
  useEffect(() => {
    if (initialDraft.id || initialDraft.location.lat != null) return;
    let cancelled = false;
    void getCurrentCoords().then((coords) => {
      if (!coords || cancelled) return;
      setDraft((current) =>
        current.location.lat != null
          ? current
          : { ...current, location: { lat: coords.lat, lng: coords.lng, name: null, source: 'auto' } }
      );
    });
    return () => {
      cancelled = true;
    };
  }, [initialDraft]);

  const amountValue = evaluateAmount(draft.amount);
  const missing = [
    amountValue === null || amountValue === 0 ? 'an amount' : null,
    draft.payeeId ? null : 'a payee',
    draft.accountId ? null : 'an account'
  ].filter(Boolean);
  const total = Math.abs(amountValue ?? 0);
  const splitError = total ? splitProblem(total, draft.categoryParts) : null;

  const save = async () => {
    if (!selectedBudget?.id || missing.length || splitError || amountValue === null || saving) return;
    const payload = toPayload(draft, selectedBudget.id, total);
    setSaving(true);
    setError(null);
    try {
      if (draft.id) await dispatch(updateTransaction({ ...payload, id: draft.id })).unwrap();
      else await dispatch(createTransaction(payload)).unwrap();
      onSaved();
      const refiled =
        draft.categoryId !== initialDraft.categoryId || draft.payeeId !== initialDraft.payeeId || isSplit(initialDraft.categoryParts);
      if (draft.id && draft.categoryId && !isSplit(draft.categoryParts) && refiled) void askAboutPayment(draft.id, selectedBudget.id);
    } catch (err) {
      setError(errorLine(err, "Couldn't save the transaction"));
    } finally {
      setSaving(false);
    }
  };

  const reject = () => {
    if (!draft.id) return;
    dispatch(updateTransactionStatus({ id: draft.id, status: 'REJECTED', version: draft.version }));
  };

  const confirmDelete = () => {
    if (!draft.id) return;
    confirmDestructive(
      'Delete transaction?',
      'This removes the transaction from its account and budget.',
      'Delete',
      async () => {
        try {
          await dispatch(deleteTransactionById({ id: draft.id as string, version: draft.version })).unwrap();
          onSaved();
        } catch (err) {
          Alert.alert("Couldn't delete the transaction", errorLine(err, 'Please try again.'));
        }
      }
    );
  };

  /** Resolves to whether the payee was added and picked. */
  const createAndPickPayee = async (name: string) => {
    try {
      const created = await dispatch(createPayee({ name })).unwrap();
      if (created.id) update({ payeeId: created.id });
      return true;
    } catch (err) {
      Alert.alert("Couldn't add payee", errorText(err));
      return false;
    }
  };

  const toggleTag = (tagId?: string) => {
    if (!tagId) return;
    setDraft((current) => ({
      ...current,
      tagIds: current.tagIds.includes(tagId) ? current.tagIds.filter((id) => id !== tagId) : [...current.tagIds, tagId]
    }));
  };

  return {
    draft,
    setDraft,
    update,
    /** the amount without its direction; 0 while there is none */
    total,
    missing,
    splitError,
    saving,
    error,
    save,
    reject,
    confirmDelete,
    createAndPickPayee,
    toggleTag
  };
}
