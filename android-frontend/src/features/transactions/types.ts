import type { LoadingState } from '../../utils/constants';
import type { CategoryPart } from './split';

export type TransactionStatus = 'MANUAL' | 'APPROVED' | 'REJECTED' | 'UNAPPROVED';

export type LocationSource = 'auto' | 'manual';

/** What a transaction read from the API and one sent to it have in common. */
interface TransactionFields {
  id?: string;
  budgetId: string;
  date: string;
  note?: string;
  status?: TransactionStatus;
  accountId: string;
  payeeId: string;
  categoryId: string | null;
  locationLat?: number | null;
  locationLng?: number | null;
  locationName?: string | null;
  locationSource?: LocationSource | null;
  /**
   * Goes up by one on every write to the row. Sent back as If-Match so a save
   * from an old copy is refused (412) instead of overwriting a newer change.
   */
  version?: number;
}

export interface Transaction extends TransactionFields {
  amount?: number;
  outflow: number | null;
  inflow: number | null;
  balance: number;
  transferTransactionId: string | null;
  transferAccountId: string | null;
  tagIds: string[];
  accountName: string;
  payeeName: string;
  categoryName: string | null;
  /** A payment split over several categories; categoryId is then the largest part. Absent when it isn't split. */
  categoryParts?: CategoryPart[] | null;
  /** What the pipeline wrote about where it came from. */
  summary?: string | null;
  /** When it happened, if the bank's message gave a time of day. */
  occurredAt?: string | null;
}

export interface TransactionDTO extends TransactionFields {
  /** Left out to keep the split it has; [] removes it. */
  categoryParts?: CategoryPart[];
  amount: number;
  tagIds?: string[];
}

export interface TransactionPrediction {
  id: string;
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
}

export interface CipherPrediction {
  id: string;
  llmReasoning?: string | null;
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
  metadata?: unknown;
  createdAt?: string;
}

export interface TransactionPredictionDetails {
  prediction?: TransactionPrediction | null;
  cipherPrediction?: CipherPrediction | null;
}

export type TransactionSourceKind = 'EMAIL' | 'SMS' | 'STATEMENT_LINE';

/**
 * A bank message or statement line behind a transaction, from
 * GET /transactions/:id/sources. `occurredAt` is set only when the source
 * gave a time of day.
 */
export interface TransactionSource {
  id: string;
  kind: TransactionSourceKind;
  rawText: string;
  channel?: string;
  merchant?: string;
  vpa?: string;
  ref?: string;
  accountHint?: string;
  direction?: 'DEBIT' | 'CREDIT';
  amount?: number;
  occurredOn?: string;
  occurredAt?: string;
  /** Points a card statement printed for this line (negative: taken back). */
  rewardPoints?: number;
  createdAt: string;
}

/** Payload for PATCH /transactions/:id/location; null lat/lng clears the pin. */
export interface TransactionLocationDTO {
  lat: number | null;
  lng: number | null;
  name?: string | null;
  source?: LocationSource;
}

/** Receipt/document attached to a transaction. */
export interface TransactionDocument {
  id: string;
  fileName: string;
  mimeType: string;
  sizeBytes: number;
  /** The PDF of an emailed bill, which is never read as a receipt. */
  fromBill?: boolean;
  /** The text of a shop's email. fromBill is set too. */
  emailedReceipt?: boolean;
  createdAt: string;
}

export interface TransactionState {
  transactions: Transaction[];
  loading: LoadingState;
  loadingMore: LoadingState;
  nextCursor: string | null;
  total: number;
  error: string | null;
}
