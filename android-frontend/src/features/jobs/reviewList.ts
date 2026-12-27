import type { JobRow } from './jobTree';
import { REASON_LABELS, foreignCurrency, needsINR, reasonOf, type ReasonGroup } from './reviewForm';
import type { InboundMessage, InboundMessageList, PipelineAdapter, PipelineStep, RerunStep } from './types';

/**
 * Messages settled on this phone, with the run they were settled in. Keyed by
 * run, so a message that's run again and parks again comes back.
 */
export type SettledRuns = Record<string, string>;

/** The inbox without what was settled since it loaded. */
export function withoutSettled(
  list: InboundMessageList | null,
  settled: SettledRuns
): { items: InboundMessage[]; count: number } {
  const all = list?.items ?? [];
  const items = all.filter((message) => settled[message.id] !== message.reportJobId);
  const total = list?.counts?.needs_review ?? all.length;
  return { items, count: Math.max(items.length, total - (all.length - items.length)) };
}

export interface ReviewGroup {
  reason: ReasonGroup;
  messages: InboundMessage[];
}

/** Messages by why they stopped, in the order Review shows them. */
export function groupByReason(items: InboundMessage[]): ReviewGroup[] {
  return (Object.keys(REASON_LABELS) as ReasonGroup[])
    .map((reason) => ({ reason, messages: items.filter((message) => reasonOf(message) === reason) }))
    .filter((group) => group.messages.length > 0);
}

/** The message to show once `id` is settled or skipped: the next one down, if any. */
export function nextAfter(ordered: InboundMessage[], id: string): InboundMessage | null {
  const index = ordered.findIndex((message) => message.id === id);
  return index < 0 ? null : (ordered[index + 1] ?? null);
}

/** The waiting message a row in Activity ended as. None once it was settled. */
export function messageOfRow(row: JobRow, items: InboundMessage[]): InboundMessage | undefined {
  return items.find((message) => row.jobs.some((job) => job.id === message.reportJobId));
}

function entitiesOf(message: InboundMessage) {
  return message.review?.draft?.entities ?? message.review?.entities;
}

/** Who was paid, else the message's first line. */
export function messageTitle(message: InboundMessage): string {
  const name = entitiesOf(message)?.merchant || message.review?.suggestion?.payeeName;
  if (name) return name;
  const firstLine = message.review?.text?.split('\n').find((line) => line.trim() !== '');
  return firstLine?.trim() || 'A bank message';
}

/** "₹180", or "₹180.50" when there are paise. Empty when no amount was read. */
export function messageAmount(message: InboundMessage): string {
  const entities = entitiesOf(message);
  const amount = Math.abs(entities?.amount ?? 0);
  if (!amount) return '';
  const currency = foreignCurrency(message.review);
  if (needsINR(message.review) && (!currency || !/^[A-Z]{3}$/.test(currency))) {
    return [currency, amount].filter(Boolean).join(' ');
  }
  return formatMoney(amount, currency);
}

export function formatMoney(amount: number, currency?: string): string {
  const digits = Number.isInteger(amount) ? 0 : 2;
  return new Intl.NumberFormat('en-IN', {
    style: 'currency',
    currency: currency && /^[A-Z]{3}$/.test(currency) ? currency : 'INR',
    minimumFractionDigits: digits,
    maximumFractionDigits: digits
  }).format(amount);
}

export const SOURCE_LABELS: Record<string, string> = { email: 'Email', sms: 'SMS', api: 'API' };

export const RERUN_STEPS: { id: RerunStep; label: string }[] = [
  { id: 'check', label: 'The start' },
  { id: 'extract', label: 'Reading the details' },
  { id: 'predict', label: 'Picking the category' }
];

/** The adapter the budget runs a step with, which a picked model runs on. */
export function stepAdapter(steps: PipelineStep[], step: RerunStep): PipelineAdapter | undefined {
  const pipelineStep = steps.find((s) => s.id === step);
  return pipelineStep?.adapters.find((adapter) => adapter.id === pipelineStep.effective.adapter);
}

/** The rerun's choice: the budget's adapter with the picked model, or nothing to keep the usual. */
export function rerunChoice(steps: PipelineStep[], step: RerunStep, modelId: string) {
  const adapter = stepAdapter(steps, step);
  return modelId && adapter ? { adapter: adapter.id, modelId } : {};
}
