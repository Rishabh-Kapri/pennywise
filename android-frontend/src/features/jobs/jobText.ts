import {
  focusJob,
  cleanupReason,
  cleanupTitle,
  isCleanupRow,
  isMessageRow,
  isReceiptRow,
  isStatementRow,
  jobLabel,
  jobState,
  lastStepLabel,
  outcomeLabel,
  outcomeReason,
  receiptPayment,
  receiptReason,
  receiptTitle,
  rowOutcome,
  rowReceipt,
  rowState,
  statementRowCount,
  waitingForServer,
  type JobRow,
  type JobState
} from './jobTree';
import type { JobProgress } from './types';

export const STATE_LABELS: Record<JobState, string> = {
  done: 'Done',
  running: 'Running',
  queued: 'Queued',
  retrying: 'Retrying',
  failed: 'Failed',
  cancelled: 'Cancelled'
};

export function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`;
}

export function rowTitle(row: JobRow): string {
  const first = row.jobs[0];
  if (first.type === 'mailbox.backfill') return 'Reading the chosen emails';
  if (first.type === 'mailbox.changed') return 'Reading the mailbox';
  if (isStatementRow(row)) return first.label || `Statement from ${formatTime(first.createdAt)}`;
  const at = `at ${formatHourMinute(first.createdAt)}`;
  if (isCleanupRow(row)) return `${cleanupTitle([row])} ${at}`;
  if (isReceiptRow(row)) return receiptPayment(row) ?? `${receiptTitle(row)} ${at}`;
  return first.label || (isMessageRow(row) ? jobLabel(first.type) : `${jobLabel(first.type)} ${at}`);
}

export function rowStatus(row: JobRow): string {
  const state = rowState(row);
  if (state !== 'done') return STATE_LABELS[state];
  if (isStatementRow(row)) return statementRowCount(row) === 0 ? 'Empty' : 'Read';
  if (rowReceipt(row)?.status === 'waiting') return 'Needs you';
  const outcome = rowOutcome(row);
  return outcome ? outcomeLabel(outcome) : STATE_LABELS.done;
}

export function rowReason(row: JobRow, reason?: string): string {
  const job = focusJob(row);
  const state = jobState(job);
  const step = lastStepLabel(row);
  if (waitingForServer(job)) return "Your AI server isn't answering. This runs when it's back, and waits up to two days.";
  if (state === 'failed') return `${step} failed after ${plural(job.attempt, 'attempt', 'attempts')}.`;
  if (state === 'retrying') return `${step} failed. Trying again, attempt ${job.attempt + 1} of ${job.maxAttempts}.`;
  if (isReceiptRow(row) && rowState(row) === 'done') return receiptReason(row);
  if (isCleanupRow(row) && rowState(row) === 'done') return cleanupReason(row);
  if (isStatementRow(row) && rowState(row) === 'done') {
    const count = statementRowCount(row);
    if (count === 0) return 'The statement was read, but no transactions were found in it.';
    const found = count === undefined ? 'the statement' : `${plural(count, 'transaction', 'transactions')} from the statement`;
    return `Read ${found}. They are waiting for you in Statements.`;
  }
  const outcome = rowOutcome(row) ?? '';
  return reason || outcomeReason(outcome) || STATE_LABELS[rowState(row)];
}

/** What a message came to, as one line under its details. */
export function outcomeNote(outcome: string | null): string {
  if (outcome === 'transaction_created') return 'Added to your budget';
  if (outcome === 'transaction_duplicate') return 'Already in your budget';
  if (outcome === 'needs_review') return 'Waiting for you';
  return ['refund', 'bill', 'receipt'].includes(outcome ?? '') && outcome ? outcomeLabel(outcome) : 'Not added';
}

/** "Queuing emails · 12 of 40". */
export function progressText(progress?: JobProgress): string | null {
  if (!progress?.message) return null;
  return progress.total ? `${progress.message} · ${progress.current ?? 0} of ${progress.total}` : progress.message;
}

export function formatHourMinute(date: string): string {
  return new Date(date).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
}

export function formatTime(date: string): string {
  return new Date(date).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
}

export function formatAgo(date: string): string {
  const minutes = Math.floor((Date.now() - new Date(date).getTime()) / 60_000);
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours}h ago` : `${Math.floor(hours / 24)}d ago`;
}

export function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m ${Math.round((ms % 60_000) / 1000)}s`;
}

/** A statement upload, or a day's uploads, as a headline. */
export function statementTitle(rows: JobRow[], active: boolean, attention: number): string {
  if (rows.length > 1) {
    const statements = plural(rows.length, 'statement', 'statements');
    if (active) return `Reading ${statements}`;
    if (attention > 0) return `${attention} of ${statements} need${attention === 1 ? 's' : ''} attention`;
    const empty = rows.filter((row) => statementRowCount(row) === 0).length;
    if (empty === rows.length) return `No transactions found in ${statements}`;
    return empty > 0 ? `${statements} read, ${empty} with no transactions` : `${statements} read`;
  }
  const state = rowState(rows[0]);
  if (state === 'failed') return "Couldn't read the statement";
  if (state === 'retrying') return 'Reading the statement, trying again';
  if (state === 'cancelled') return 'Statement cancelled';
  if (active) return 'Reading the statement';
  const count = statementRowCount(rows[0]);
  if (count === 0) return 'No transactions found in the statement';
  return count === undefined ? 'Statement read' : `${plural(count, 'transaction', 'transactions')} read from a statement`;
}
