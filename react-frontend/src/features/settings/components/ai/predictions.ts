import type { CipherPrediction } from '@/features/transactions/types/transaction.types';

export type PredictionSource = 'RULE' | 'VECTOR' | 'LLM' | 'MANUAL' | 'UNCATEGORIZED';

/**
 * Fixed order and meaning per source. Colour follows the source (CSS
 * `data-source`), never its rank, so filtering never repaints a segment.
 */
export const SOURCES: { id: PredictionSource; label: string; hint: string }[] = [
  { id: 'RULE', label: 'Payee rule', hint: 'Matched one of your payee rules' },
  { id: 'VECTOR', label: 'Similar transaction', hint: 'Matched a similar past transaction' },
  { id: 'LLM', label: 'AI model', hint: 'Decided by your AI provider' },
  { id: 'MANUAL', label: 'Manual', hint: 'Entered by hand' },
  { id: 'UNCATEGORIZED', label: 'Uncategorized', hint: 'No prediction was made' },
];

export function sourceOf(prediction: CipherPrediction): PredictionSource {
  const source = (prediction.source ?? 'UNCATEGORIZED').toUpperCase();
  return SOURCES.some((s) => s.id === source) ? (source as PredictionSource) : 'UNCATEGORIZED';
}

export function formatPercent(value?: number | null): string {
  if (value === null || value === undefined) return '—';
  const percent = value <= 1 ? value * 100 : value;
  return `${percent.toFixed(percent >= 10 ? 0 : 1)}%`;
}

export function payeeChanged(p: CipherPrediction) {
  return Boolean(p.hasUserCorrected && p.actualPayeeId && p.actualPayeeId !== p.predictedPayeeId);
}

export function categoryChanged(p: CipherPrediction) {
  return Boolean(p.hasUserCorrected && p.actualCategoryId && p.actualCategoryId !== p.predictedCategoryId);
}
