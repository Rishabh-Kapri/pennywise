import { todayKey } from '../../utils/date';
import { signedParts, type CategoryPart } from './split';
import type { Transaction, TransactionDTO } from './types';
import type { TransactionStatus } from './types';
import type { DraftLocation } from './components/TransactionLocationRow';

export type TxnDraft = {
  id?: string;
  accountId: string;
  payeeId: string;
  categoryId: string | null;
  /** The split, if any; [] once it has been removed. */
  categoryParts?: CategoryPart[];
  date: string;
  /** what was typed, possibly a sum like "450+120" */
  amount: string;
  direction: 'outflow' | 'inflow';
  note: string;
  tagIds: string[];
  status?: TransactionStatus;
  location: DraftLocation;
  /** The version the draft was opened at, sent as If-Match when saving. */
  version?: number;
  /** The transaction as loaded, for the read-only details. */
  original?: Transaction;
};

export function createDraft(txn?: Transaction): TxnDraft {
  const inflow = txn?.inflow ?? 0;
  const outflow = txn?.outflow ?? 0;
  const magnitude = inflow > 0 ? inflow : outflow;
  return {
    id: txn?.id,
    accountId: txn?.accountId ?? '',
    payeeId: txn?.payeeId ?? '',
    categoryId: txn?.categoryId ?? null,
    categoryParts: txn?.categoryParts ?? undefined,
    date: txn?.date?.slice(0, 10) ?? todayKey(),
    amount: txn ? String(Math.abs(magnitude || (txn.amount ?? 0))) : '',
    direction: inflow > 0 ? 'inflow' : 'outflow',
    note: txn?.note ?? '',
    tagIds: txn?.tagIds ?? [],
    status: txn?.status,
    version: txn?.version,
    original: txn,
    location: {
      lat: txn?.locationLat ?? null,
      lng: txn?.locationLng ?? null,
      name: txn?.locationName ?? null,
      source: txn?.locationSource ?? null
    }
  };
}

/** The request body for a draft of `magnitude`, the amount without its direction. */
export function toPayload(draft: TxnDraft, budgetId: string, magnitude: number): TransactionDTO {
  const amount = draft.direction === 'inflow' ? magnitude : -magnitude;
  return {
    id: draft.id,
    budgetId,
    accountId: draft.accountId,
    payeeId: draft.payeeId,
    categoryId: draft.categoryId,
    categoryParts: draft.categoryParts && signedParts(amount, draft.categoryParts),
    date: draft.date,
    amount,
    note: draft.note,
    // saving a transaction the AI created is the review, as on the web
    status: draft.status === 'UNAPPROVED' ? 'APPROVED' : draft.status,
    tagIds: draft.tagIds,
    // pass location through so a plain edit doesn't wipe an existing pin
    locationLat: draft.location.lat,
    locationLng: draft.location.lng,
    locationName: draft.location.name,
    locationSource: draft.location.lat != null ? (draft.location.source ?? 'manual') : null,
    version: draft.version
  };
}
