import type { JobProgress } from './types/job.types';
import {
  focusJob,
  cleanupReason,
  cleanupTitle,
  isCleanupRow,
  isMessageRow,
  isParked,
  isStatementRow,
  isReceiptRow,
  receiptPayment,
  receiptReason,
  receiptTitle,
  waitingForServer,
  jobLabel,
  jobState,
  lastStepLabel,
  outcomeLabel,
  outcomeReason,
  rowOutcome,
  rowState,
  statementRowCount,
  type JobRow,
  type JobState,
} from './jobTree';
import { formatHourMinute } from './jobTime';

/** The words for one email, statement or job in the activity list. */

export const STATE_LABELS: Record<JobState, string> = {
  done: 'Done',
  running: 'Running',
  queued: 'Queued',
  retrying: 'Retrying',
  failed: 'Failed',
  cancelled: 'Cancelled',
};

export function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`;
}

export function rowTitle(row: JobRow): string {
  const first = row.jobs[0];
  if (first.type === 'mailbox.backfill') return 'Reading the chosen emails';
  if (first.type === 'mailbox.changed') return 'Reading the mailbox';
  if (isStatementRow(row)) return first.label || `Statement from ${formatHourMinute(first.createdAt)}`;
  const at = `at ${formatHourMinute(first.createdAt)}`;
  if (isCleanupRow(row)) return `${cleanupTitle([row])} ${at}`;
  if (isReceiptRow(row)) return receiptPayment(row) ?? `${receiptTitle(row)} ${at}`;
  return first.label || (isMessageRow(row) ? jobLabel(first.type) : `${jobLabel(first.type)} ${at}`);
}

/** The short status on the right of a row. */
export function rowStatus(row: JobRow): string {
  const state = rowState(row);
  if (state !== 'done') return STATE_LABELS[state];
  const outcome = rowOutcome(row);
  return outcome ? outcomeLabel(outcome) : STATE_LABELS.done;
}

/** Only shown on rows that need attention; the section explains the others. */
export function rowSubtitle(row: JobRow): string {
  const verbs: Partial<Record<JobState, string>> = { failed: 'Failed at', retrying: 'Retrying' };
  const stopped = isParked(row) ? 'Waiting at' : 'Stopped at';
  return `${verbs[rowState(row)] ?? stopped} ${lastStepLabel(row)}`;
}

/** Why a row ended up where it did, in a sentence. */
export function rowReason(row: JobRow, reason?: string): string {
  const job = focusJob(row);
  const state = jobState(job);
  const step = lastStepLabel(row);
  if (waitingForServer(job)) return "Your AI server isn't answering. This runs when it's back, and waits up to two days.";
  if (state === 'failed') return `${step} failed after ${plural(job.attempt, 'attempt', 'attempts')}.`;
  if (state === 'retrying') {
    return `${step} failed. Trying again, attempt ${job.attempt + 1} of ${job.maxAttempts}.`;
  }
  if (isReceiptRow(row) && rowState(row) === 'done') return receiptReason(row);
  if (isCleanupRow(row) && rowState(row) === 'done') return cleanupReason(row);
  if (isStatementRow(row) && rowState(row) === 'done') {
    const count = statementRowCount(row);
    if (count === 0) return 'The statement was read, but no transactions were found in it.';
    const found =
      count === undefined ? 'the statement' : `${plural(count, 'transaction', 'transactions')} from the statement`;
    return `Read ${found}. They are waiting for you to review.`;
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
