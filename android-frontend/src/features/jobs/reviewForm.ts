// Keep in step with react-frontend/src/features/jobs/reviewForm.ts.
import type { Account } from '../accounts/types';
import type { Category } from '../category/types';
import type { InboundMessage, MessageReview, MessageReviewReason, ReviewChoice } from './types';

/** How Review names each reason, in the order its groups are shown. */
export const REASON_LABELS: Record<MessageReviewReason | 'other', string> = {
  no_category: 'No category picked',
  predict_off: 'Unknown payee',
  unknown_account: 'Unknown account',
  foreign_currency: 'Foreign currency',
  unverified_sender: 'Sender not confirmed',
  possible_duplicate: 'May already be added',
  unverified: "Details didn't match",
  unsure: 'Not sure it was a payment',
  step_failed: 'A step failed',
  other: 'Other',
};

export type ReasonGroup = keyof typeof REASON_LABELS;

export function reasonOf(message: InboundMessage): ReasonGroup {
  const reason = message.review?.reason;
  return reason && reason in REASON_LABELS ? reason : 'other';
}

// Keep the aliases in step with foreignCurrency in the API. A source can
// still name a foreign currency when the extraction left it out.
export function foreignCurrency(review?: Partial<MessageReview>): string | undefined {
  const resume = review?.resume?.payload;
  const currencies = [
    review?.draft?.entities?.currency,
    review?.draft?.source?.currency,
    review?.entities?.currency,
    resume?.entities?.currency,
    resume?.source?.currency,
  ];
  return currencies.map((c) => c?.trim().toUpperCase()).find((c) => c && !['INR', 'RS', 'RS.', '₹', 'RUPEE', 'RUPEES'].includes(c));
}

export function needsINR(review?: Partial<MessageReview>): boolean {
  return review?.reason === 'foreign_currency' || !!foreignCurrency(review);
}

export function canContinueReview(review?: MessageReview): boolean {
  return !!review?.resume && !needsINR(review);
}

/** The form's fields, as text while a person edits them. */
export interface ReviewForm {
  payeeName: string;
  categoryId: string;
  accountId: string;
  amount: string;
  requiresINR?: boolean;
  direction: 'debit' | 'credit';
  date: string;
}

/** The part of a timestamp the form uses. Go's zero time means no date was read. */
function dateOnly(value?: string): string | undefined {
  return value && !value.startsWith('0001') ? value.slice(0, 10) : undefined;
}

function today(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** The categories a transaction can go in. */
export function choosableCategories(categories: Category[]): Category[] {
  return categories
    .filter((category) => category.id && !category.deleted && !category.hidden)
    .sort((a, b) => a.name.localeCompare(b.name));
}

/** The accounts a transaction can go in. */
export function choosableAccounts(accounts: Account[]): Account[] {
  return accounts.filter((account) => account.id && !account.deleted && !account.closed);
}

/**
 * Category names from the model may carry an emoji or trailing spaces the
 * budget's names don't, the same leniency the pipeline's match has.
 */
function nameKey(name: string): string {
  return name
    .toLowerCase()
    .replace(/^[^\p{L}\p{N}]+/u, '')
    .trim();
}

/** What the pipeline already worked out, ready for a person to check. */
export function prefill(message: InboundMessage, accounts: Account[], categories: Category[]): ReviewForm {
  const review = message.review;
  const draft = review?.draft;
  const entities = draft?.entities ?? review?.entities;
  const prediction = draft?.prediction?.payeeName ? draft.prediction : review?.suggestion;

  const wanted = prediction?.categoryName ? nameKey(prediction.categoryName) : '';
  const category = wanted ? categories.find((c) => nameKey(c.name) === wanted) : undefined;

  // The same match the pipeline makes: the first run of digits against the account's suffix.
  const suffix = entities?.account?.match(/\d+/)?.[0];
  const account = suffix ? accounts.find((candidate) => candidate.suffix === suffix) : undefined;

  const requiresINR = needsINR(review);
  const amount = Math.abs(entities?.amount ?? 0);
  return {
    payeeName: prediction?.payeeName || entities?.merchant || '',
    categoryId: category?.id ?? '',
    accountId: account?.id ?? '',
    requiresINR,
    amount: !requiresINR && amount ? String(amount) : '',
    direction: draft?.verdict?.type === 'credit' ? 'credit' : 'debit',
    date: dateOnly(entities?.date) ?? dateOnly(draft?.message?.receivedAt) ?? dateOnly(message.reportedAt) ?? today(),
  };
}

/** The choice to send, or what's missing from the form. */
export function toChoice(form: ReviewForm): ReviewChoice | string {
  const amount = Number(form.amount);
  if (!form.payeeName.trim()) return 'Enter a payee.';
  if (!form.categoryId) return 'Choose a category.';
  if (!form.accountId) return 'Choose an account.';
  if (!Number.isFinite(amount) || amount <= 0) {
    return form.requiresINR ? 'Open this message and enter the amount in INR.' : 'Enter an amount above zero.';
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date)) return 'Choose a date.';
  return {
    payeeName: form.payeeName.trim(),
    categoryId: form.categoryId,
    accountId: form.accountId,
    amount,
    ...(form.requiresINR && { currency: 'INR' as const }),
    direction: form.direction,
    date: form.date,
  };
}
