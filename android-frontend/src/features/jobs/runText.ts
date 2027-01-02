import { STATE_LABELS, formatHourMinute, plural, statementTitle } from './jobText';
import { billsTitle, cleanupTitle, isCleanupRow, isAttachedReceipt, jobLabel, receiptPayment, receiptsTitle, receiptTitle, rowState } from './jobTree';
import type { ListedRun } from './runGroups';

export function dayLabel(date: string): string {
  const day = new Date(date);
  const yesterday = new Date();
  yesterday.setDate(yesterday.getDate() - 1);
  if (day.toDateString() === new Date().toDateString()) return 'Today';
  if (day.toDateString() === yesterday.toDateString()) return 'Yesterday';
  return day.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
}

/** What became of a finished batch. `items` is already counted, like "3 emails". */
function outcomeTitle(items: string, attention: number, created: number): string {
  if (attention > 0) return `${attention} of ${items} need${attention === 1 ? 's' : ''} attention`;
  if (created > 0) return `${plural(created, 'transaction', 'transactions')} from ${items}`;
  return `${items}, no transactions`;
}

export function runTitle(run: ListedRun, attention: number, created: number): string {
  if (run.kind === 'statement') return statementTitle(run.rows, run.active, attention);
  if (run.kind === 'receipt') {
    if (run.rows.length === 1) return receiptTitle(run.rows[0]);
    return isAttachedReceipt(run.rows[0]) ? receiptsTitle(run.rows) : billsTitle(run.rows);
  }
  if (isCleanupRow(run.rows[0])) return cleanupTitle(run.rows);
  if (run.kind === 'other') return jobLabel(run.root.type) + (run.rows.length > 1 ? `, ${run.rows.length} times` : '');
  if (run.kind === 'message') {
    if (!run.startedAt) return run.root.label || 'Message';
    const messages = plural(run.emailCount, 'message', 'messages');
    return run.active ? `Processing ${messages}` : outcomeTitle(messages, attention, created);
  }
  const emails = plural(run.emailCount, 'email', 'emails');
  const isImport = run.root.type === 'mailbox.backfill';
  if (run.reading) return isImport ? 'Starting your import' : 'Syncing your mailbox';
  if (run.active) return `${isImport ? 'Importing' : 'Processing'} ${emails}`;
  if (run.emailCount === 0) return attention > 0 ? "Couldn't read the mailbox" : 'No new emails';
  if (isImport && attention === 0 && created === 0) return `${emails} imported, no transactions`;
  return outcomeTitle(emails, attention, created);
}

/** Source and time. The day is in the heading above the card. */
export function runMeta(run: ListedRun): string {
  const spansTime = run.startedAt && formatHourMinute(run.startedAt) !== formatHourMinute(run.root.createdAt);
  const time = spansTime
    ? `${formatHourMinute(run.startedAt!)} – ${formatHourMinute(run.root.createdAt)}`
    : formatHourMinute(run.root.createdAt);
  if (run.kind === 'mailbox') return `${run.root.label || 'Mailbox'} · ${time}`;
  if (run.kind === 'statement') return `${(!run.startedAt && run.root.label) || 'Statements'} · ${time}`;
  if (run.kind === 'message') {
    const source = { sms: 'SMS', api: 'API', email: 'Email' }[run.root.source ?? ''] ?? 'Message';
    return `${source} · ${time}`;
  }
  if (run.kind === 'receipt') return [run.rows.length === 1 && receiptPayment(run.rows[0]), time].filter(Boolean).join(' · ');
  return `${STATE_LABELS[rowState({ jobs: [run.root], children: [] })]} · ${time}`;
}
