import { getTodaysDate } from '@/utils/date.utils';
import { signedParts } from '../split';
import { TransactionStatus, type Transaction, type TransactionDTO } from '../types/transaction.types';

export function buildTransactionPayload(txn: Transaction): TransactionDTO {
  // form inputs can leave strings behind; the API wants a number
  const outflow = Number(txn.outflow) || 0;
  const inflow = Number(txn.inflow) || 0;
  const amount = outflow ? -Math.abs(outflow) : Math.abs(inflow);
  return {
    id: txn.id || undefined,
    budgetId: txn.budgetId,
    accountId: txn.accountId,
    payeeId: txn.payeeId,
    categoryId: txn.categoryId === '' ? null : txn.categoryId,
    date: txn.date,
    amount,
    categoryParts: txn.categoryParts ? signedParts(amount, txn.categoryParts) : undefined,
    note: txn.note ?? '',
    status: txn.status ?? TransactionStatus.MANUAL,
    tagIds: txn.tagIds ?? [],
    // pass location through so a plain edit doesn't wipe an existing pin
    locationLat: txn.locationLat ?? null,
    locationLng: txn.locationLng ?? null,
    locationName: txn.locationName ?? null,
    locationSource: txn.locationSource ?? null,
  };
}

export function createEmptyTransaction({
  budgetId,
  accountId,
  balance,
}: {
  budgetId: string;
  accountId: string;
  balance: number;
}): Transaction {
  return {
    id: '',
    budgetId,
    date: getTodaysDate(),
    outflow: null,
    inflow: null,
    balance,
    note: '',
    accountName: '',
    accountId,
    payeeName: '',
    payeeId: '',
    categoryName: '',
    categoryId: '',
    transferAccountId: null,
    transferTransactionId: null,
    tagIds: [],
  };
}

/** Editing a transaction the pipeline left unapproved approves it. */
export function approvedByEdit(txn: Transaction): Transaction {
  return txn.status === TransactionStatus.UNAPPROVED ? { ...txn, status: TransactionStatus.APPROVED } : txn;
}
