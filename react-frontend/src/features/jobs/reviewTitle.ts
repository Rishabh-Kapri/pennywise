import { foreignCurrency, needsINR } from './reviewForm';
import { formatCurrency } from '@/utils/format';
import type { InboundMessage } from './types/job.types';

/** "Swiggy · ₹420", else the message's first line. */
export function reviewTitle(message: InboundMessage): string {
  const review = message.review;
  const e = review?.draft?.entities ?? review?.entities;
  const merchant = e?.merchant || review?.suggestion?.payeeName;
  const amount = e?.amount
    ? needsINR(review)
      ? [foreignCurrency(review), Math.abs(e.amount)].filter(Boolean).join(' ')
      : formatCurrency(Math.abs(e.amount))
    : '';
  if (merchant && amount) return `${merchant} · ${amount}`;
  if (merchant || amount) return merchant || amount;
  const firstLine = review?.text?.split('\n').find((line) => line.trim() !== '');
  return firstLine?.trim() || 'A bank message';
}
