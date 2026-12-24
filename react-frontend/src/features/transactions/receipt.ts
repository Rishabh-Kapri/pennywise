import { isSplit, mainCategory, rupees, type CategoryPart } from './split';

/**
 * A split suggested from the receipts attached to a payment. The server reads
 * them and does the sums. The web and Android apps carry the same file; keep
 * them in step.
 */
export interface ReceiptItem {
  name: string;
  amount: number;
}

export interface ReceiptPart {
  /** null for items none of the user's categories fits. */
  categoryId: string | null;
  amount: number;
  items: ReceiptItem[];
}

export interface ReceiptSuggestion {
  shop?: string;
  date?: string;
  parts: ReceiptPart[];
  /** Charges (or, below zero, discounts) spread over the parts. */
  shared: number;
  /** Why nothing is suggested; `items` is then what was read. */
  problem?: string;
  items?: ReceiptItem[];
}

export interface ReceiptView {
  status: 'none' | 'reading' | 'ready' | 'failed';
  error?: string;
  suggestion?: ReceiptSuggestion;
}

/** How often to look while a receipt is being read. */
export const RECEIPT_POLL_MS = 3000;

/** The suggestion as the split editor takes it. Items without a category leave one to choose. */
export const suggestedParts = (suggestion: ReceiptSuggestion): CategoryPart[] =>
  suggestion.parts.map(({ categoryId, amount }) => ({ categoryId: categoryId ?? '', amount }));

/** What the button that takes the suggestion says, or null when there is nothing to take. */
export function applyLabel(
  suggestion: ReceiptSuggestion,
  current: { categoryId?: string | null; categoryParts?: readonly CategoryPart[] | null },
  nameOf: (id: string) => string | undefined,
): string | null {
  const parts = suggestedParts(suggestion);
  if (isSplit(parts)) {
    const key = (list: readonly CategoryPart[]) =>
      list.map((part) => `${part.categoryId}:${Math.round(Math.abs(part.amount) * 100)}`).sort().join();
    return isSplit(current.categoryParts) && key(current.categoryParts) === key(parts) ? null : 'Use this split';
  }
  const only = mainCategory(parts);
  if (!only || (only === current.categoryId && !isSplit(current.categoryParts))) return null;
  return `Use ${nameOf(only) ?? 'this category'}`;
}

/** "Includes ₹40 of charges, shared by price", or null when there are none. */
export const sharedNote = ({ shared }: ReceiptSuggestion) =>
  Math.round(shared * 100)
    ? `Includes ${rupees(Math.abs(shared))} of ${shared < 0 ? 'discounts' : 'charges'}, shared by price`
    : null;
