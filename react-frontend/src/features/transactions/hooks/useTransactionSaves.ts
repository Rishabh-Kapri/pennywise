import { useCallback, useRef } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { runJobAction } from '@/features/jobs/store/jobSlice';
import { errorMessage, errorText, toast } from '@/utils';
import { formatBudgetAmount } from '@/utils/format';
import {
  createTransaction,
  deleteTransactionById,
  isVersionConflict,
  locationFields,
  refreshTransactionList,
  updateTransactionLocation,
  updateTransaction,
  updateTransactionStatus,
} from '../store/transactionSlice';
import { askAboutPayment } from '@/features/memory/paymentQuestion';
import { isSplit, splitProblem } from '../split';
import { TransactionStatus, type Transaction, type TransactionLocationDTO } from '../types/transaction.types';
import { transactionNet } from '../utils/amount';
import { approvedByEdit, buildTransactionPayload } from '../utils/transactionDraft';
import type { OpenTransaction } from './useOpenTransaction';

/** "Swiggy · −₹450", the line under a transaction toast. */
function describeTxn(txn: Transaction) {
  const inflow = Number(txn.inflow) || 0;
  const outflow = Number(txn.outflow) || 0;
  const amount = outflow ? `−${formatBudgetAmount(outflow)}` : `+${formatBudgetAmount(inflow)}`;
  return `${txn.payeeName || 'No payee'} · ${amount}`;
}

export type TransactionSaves = ReturnType<typeof useTransactionSaves>;

/** Saves the open transaction: a field at a time from its row, or all of it from the panel. */
export function useTransactionSaves(open: OpenTransaction, transactions: readonly Transaction[], budgetId: string) {
  const { txn: openTxn, isAddingNew, dismissJobIdRef, reset, setTxn } = open;
  const selectedId = useRef(openTxn?.id);
  selectedId.current = openTxn?.id;
  const dispatch = useAppDispatch();

  const update = useCallback(
    (txn: Transaction) =>
      dispatch(updateTransaction({ payload: buildTransactionPayload(txn), optimisticTransaction: txn })),
    [dispatch],
  );

  // On conflict reload the list, keeping the draft pinned to its original version.
  const writeError = useCallback(
    (err: unknown) => {
      if (!isVersionConflict(err)) return errorMessage(err, 'Please try again.');
      dispatch(refreshTransactionList());
      return errorText('TRANSACTION_VERSION_CONFLICT');
    },
    [dispatch],
  );

  const reportFailure = useCallback(
    (title: string, err: unknown) => toast.error(title, { description: writeError(err) }),
    [writeError],
  );

  const saveLocation = useCallback(
    async (location: TransactionLocationDTO) => {
      if (!openTxn?.id) return;
      const { id, version, pendingEditId } = openTxn;
      try {
        const saved = await dispatch(updateTransactionLocation({ id, version, pendingEditId, location })).unwrap();
        setTxn((current) => {
          if (current?.id !== id || saved.id !== id || !saved.version || (current.version ?? 0) >= saved.version) {
            return current;
          }
          return { ...current, ...locationFields(saved), pendingEditId: undefined };
        });
      } catch (err) {
        throw new Error(writeError(err));
      }
    },
    [openTxn, dispatch, setTxn, writeError],
  );

  /** After a save, an edit to the category or payee may change where future payments go. */
  const askIfRefiled = useCallback(
    (after: Transaction) => {
      if (!after.id || !after.categoryId || isSplit(after.categoryParts)) return;
      const before = transactions.find((txn) => txn.id === after.id);
      if (before && before.categoryId === after.categoryId && before.payeeId === after.payeeId && !isSplit(before.categoryParts)) return;
      void askAboutPayment(after.id, budgetId);
    },
    [transactions, budgetId],
  );

  const autoSave = useCallback(
    (changes: Partial<Transaction>) => {
      if (!openTxn?.id || isAddingNew) return;
      if (Object.entries(changes).every(([key, value]) => (openTxn[key as keyof Transaction] ?? '') === (value ?? ''))) {
        return;
      }
      const next = approvedByEdit({ ...openTxn, ...changes });
      const request = update(next);
      request.unwrap()
        .then((saved) => {
          // Only advance the version in an editor opened from this optimistic row.
          setTxn((current) => current?.pendingEditId === request.requestId
            ? { ...current, version: saved.version, pendingEditId: undefined }
            : current);
          toast.success('Changes saved', { description: describeTxn(next) });
          askIfRefiled(next);
        })
        .catch((err) => reportFailure("Couldn't save your change", err));
    },
    [openTxn, isAddingNew, update, setTxn, askIfRefiled, reportFailure],
  );

  /** Saves a text field when it loses focus. */
  const saveInput = useCallback(
    (key: keyof Transaction, value: string) => {
      if (!openTxn || (key !== 'note' && !value)) return;
      autoSave({ [key]: value });
    },
    [openTxn, autoSave],
  );

  const save = useCallback(async () => {
    if (!openTxn) return;
    if (!openTxn.accountId) {
      toast.warning('Pick an account', { description: 'Every transaction belongs to an account.' });
      return;
    }
    const problem = splitProblem(transactionNet(openTxn), openTxn.categoryParts);
    if (problem) {
      toast.warning('Finish the split first', { description: problem });
      return;
    }
    try {
      if (isAddingNew) {
        await dispatch(createTransaction(buildTransactionPayload(openTxn))).unwrap();
        toast.success('Transaction added', { description: describeTxn(openTxn) });
        if (dismissJobIdRef.current) {
          // The transaction is saved either way; the email just stays in Jobs.
          dispatch(runJobAction({ id: dismissJobIdRef.current, action: 'dismiss' }));
        }
        dispatch(refreshTransactionList());
      } else {
        await update(approvedByEdit(openTxn)).unwrap();
        toast.success('Transaction updated', { description: describeTxn(openTxn) });
        askIfRefiled(openTxn);
      }
      if (selectedId.current === openTxn.id) reset();
    } catch (err) {
      reportFailure(isAddingNew ? "Couldn't add the transaction" : "Couldn't update the transaction", err);
    }
  }, [openTxn, isAddingNew, dismissJobIdRef, dispatch, reset, update, askIfRefiled, reportFailure]);

  const remove = useCallback(async () => {
    if (!openTxn?.id) return;
    try {
      const { id, version, pendingEditId } = openTxn;
      await dispatch(deleteTransactionById({ id, version, pendingEditId })).unwrap();
      dispatch(refreshTransactionList());
      toast.success('Transaction deleted', { description: describeTxn(openTxn) });
      if (selectedId.current === openTxn.id) reset();
    } catch (err) {
      reportFailure("Couldn't delete the transaction", err);
    }
  }, [openTxn, dispatch, reset, reportFailure]);

  const setStatus = useCallback(
    async (status: typeof TransactionStatus.APPROVED | typeof TransactionStatus.REJECTED) => {
      if (!openTxn?.id) return;
      const approving = status === TransactionStatus.APPROVED;
      try {
        const { id, version, pendingEditId } = openTxn;
        await dispatch(updateTransactionStatus({ id, version, pendingEditId, status })).unwrap();
        toast.success(approving ? 'Transaction approved' : 'Transaction rejected', {
          description: describeTxn(openTxn),
        });
        if (selectedId.current === openTxn.id) reset();
      } catch (err) {
        reportFailure(approving ? "Couldn't approve the transaction" : "Couldn't reject the transaction", err);
      }
    },
    [openTxn, dispatch, reset, reportFailure],
  );

  return { autoSave, saveInput, save, remove, setStatus, saveLocation };
}
