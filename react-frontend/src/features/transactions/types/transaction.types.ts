import type { ReactNode } from 'react';
import type { LoadingState } from "@/utils";
import type { CategoryPart } from '../split';

export const TransactionStatus = {
  MANUAL: 'MANUAL',
  APPROVED: 'APPROVED',
  REJECTED: 'REJECTED',
  UNAPPROVED: 'UNAPPROVED',
} as const;

export type TransactionStatus = typeof TransactionStatus[keyof typeof TransactionStatus];

export const LocationSource = {
  AUTO: 'auto',
  MANUAL: 'manual',
} as const;

export type LocationSource = typeof LocationSource[keyof typeof LocationSource];

export interface Transaction {
  id?: string;
  budgetId: string;
  date: string;
  amount?: number;
  outflow: number | null;
  inflow: number | null;
  balance: number;
  note?: string;
  status?: TransactionStatus;
  dedupeHash?: string | null;
  rawBankText?: string | null;
  summary?: string | null;
  transferTransactionId: string | null,
  transferAccountId: string | null,
  tagIds: string[];
  accountName: string;
  accountId: string;
  payeeName: string;
  payeeId: string;
  categoryName: string | null;
  categoryId: string | null;
  /**
   * A payment split over several categories; categoryId is then the largest part.
   * Absent when it isn't split, [] once the user has removed the split.
   */
  categoryParts?: CategoryPart[] | null;
  locationLat?: number | null;
  locationLng?: number | null;
  locationName?: string | null;
  locationSource?: LocationSource | null;
  /** When the bank's message says the payment happened; absent without a time of day. Read only. */
  occurredAt?: string | null;
  deleted?: boolean;
  createdAt?: string;
  updatedAt?: string;
  /**
   * Goes up by one on every write to the row. Sent back as If-Match so a save
   * from an old copy is refused (412) instead of overwriting a newer change.
   */
  version?: number;
  /** Only on an optimistic row. A draft copied from it depends on this save. */
  pendingEditId?: string;
}

export interface TransactionPrediction {
  id: string;
  budgetId: string;
  transactionId: string;
  emailText?: string | null;
  amount?: number | null;
  account?: string | null;
  accountPrediction?: number | null;
  payee?: string | null;
  payeePrediction?: number | null;
  category?: string | null;
  categoryPrediction?: number | null;
  hasUserCorrected?: boolean | null;
  userCorrectedAccount?: string | null;
  userCorrectedPayee?: string | null;
  userCorrectedCategory?: string | null;
  createdAt?: string;
  updatedAt?: string;
  deleted?: boolean;
}

export interface CipherPrediction {
  id: string;
  budgetId: string;
  transactionId: string;
  emailText?: string | null;
  llmReasoning?: string | null;
  metadata?: unknown;
  amount?: number | null;
  extractedAccount?: string | null;
  extractedPayee?: string | null;
  predictedPayeeId?: string | null;
  predictedCategoryId?: string | null;
  accountConfidence?: number | null;
  payeeConfidence?: number | null;
  categoryConfidence?: number | null;
  source?: string;
  hasUserCorrected?: boolean;
  actualPayeeId?: string | null;
  actualCategoryId?: string | null;
  createdAt?: string;
  updatedAt?: string;
  deleted?: boolean;
}

export interface TransactionPredictionDetails {
  prediction?: TransactionPrediction | null;
  cipherPrediction?: CipherPrediction | null;
}

export interface TransactionDTO {
  id?: string;
  budgetId: string;
  accountId: string;
  payeeId: string;
  categoryId: string | null;
  /** Left out to keep the split it has; [] removes it. */
  categoryParts?: CategoryPart[];
  date: string;
  amount: number;
  note?: string;
  status?: TransactionStatus;
  tagIds?: string[];
  locationLat?: number | null;
  locationLng?: number | null;
  locationName?: string | null;
  locationSource?: LocationSource | null;
}

/** Payload for PATCH /transactions/:id/location; null lat/lng clears the pin. */
export interface TransactionLocationDTO {
  lat: number | null;
  lng: number | null;
  name?: string | null;
  source?: LocationSource;
}

/** Receipt/document attached to a transaction. */
export type TransactionSourceKind = 'EMAIL' | 'SMS' | 'STATEMENT_LINE';

/**
 * A bank email, SMS or statement line that reported a transaction
 * (GET /transactions/:id/sources). Fields the source didn't state are absent.
 * `occurredAt` is set only when the source gave a time of day.
 */
export interface TransactionSource {
  id: string;
  kind: TransactionSourceKind;
  origin: 'BACKFILL' | 'PIPELINE';
  rawText: string;
  channel?: string;
  merchant?: string;
  vpa?: string;
  ref?: string;
  accountHint?: string;
  direction?: 'DEBIT' | 'CREDIT';
  amount?: number;
  currency?: string;
  occurredOn?: string;
  occurredAt?: string;
  /** Points a card statement printed for this line (negative: taken back). */
  rewardPoints?: number;
  createdAt: string;
}

export interface TransactionStatusDTO {
  id: string;
  status: Extract<TransactionStatus, typeof TransactionStatus.APPROVED | typeof TransactionStatus.REJECTED>;
}

export interface TransactionState {
  transactions: Transaction[];
  /** Displayed over the confirmed rows until each transaction's last edit settles. */
  optimisticTransactions: Record<string, Transaction>;
  loading: LoadingState;
  loadingMore: LoadingState;
  nextCursor: string | null;
  total: number;
  /** Waiting for approval across the whole list, not just the loaded page. */
  pendingApprovalCount: number;
  error: string | null;
  /** The query string the list was last loaded with. */
  query: string | null;
  /** The newest list request; answers to older ones are dropped. */
  requestId: string | null;
}

export interface MonthGroupStats {
  count: number;
  totalInflow: number;
  totalOutflow: number;
}

export type ListItem =
  | { type: 'header'; key: string; label: string; stats: MonthGroupStats }
  | { type: 'row'; txn: Transaction; originalIndex: number };

/** A column of the transactions table. */
export interface TransactionColumns {
  key: Exclude<keyof Transaction, 'categoryParts'>;
  label: string;
  layout: {
    flex: string;
    textAlign: 'left' | 'right' | 'center' | 'justify';
    minWidth?: number | string;
    overflow?: string;
  };
  className?: string[];
  headerClassName?: string[];
  render?: (txn: Transaction) => ReactNode;
}
