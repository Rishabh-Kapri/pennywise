import type { DocumentReading } from '../reading';

/** Filter for the budget-wide document library. */
export type DocumentKind = '' | 'image' | 'pdf';

/** A receipt or other file attached to a transaction (`model.Document`). */
export interface DocumentFile {
  id: string;
  budgetId: string;
  transactionId: string;
  fileName: string;
  mimeType: string;
  sizeBytes: number;
  /** The PDF of an emailed bill, which is never read as a receipt. */
  fromBill?: boolean;
  /** The text of a shop's email. fromBill is set too. */
  emailedReceipt?: boolean;
  createdAt: string;
  updatedAt: string;
}

/**
 * A document plus the transaction context needed to render a library tile.
 * Mirrors `model.DocumentListItem` on the API — the embedded document fields
 * are flattened into the same JSON object by Go's struct embedding.
 */
export interface DocumentListItem extends DocumentFile {
  transactionDate: string;
  transactionAmount: number;
  payeeName?: string;
  accountName?: string;
  categoryName?: string;
  /** It can be read as a receipt, or read again. */
  readable?: boolean;
  /** What was read off it. Missing when it can't be read as a receipt. */
  reading?: DocumentReading;
}

export interface DocumentLibraryResponse {
  data: DocumentListItem[];
  total: number;
  hasMore: boolean;
}

export interface DocumentFilters {
  search: string;
  kind: DocumentKind;
  startDate: string;
  endDate: string;
}

export const EMPTY_DOCUMENT_FILTERS: DocumentFilters = {
  search: '',
  kind: '',
  startDate: '',
  endDate: '',
};
