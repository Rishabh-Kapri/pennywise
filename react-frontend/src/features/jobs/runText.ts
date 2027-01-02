import { billsTitle, cleanupTitle, isCleanupRow, isAttachedReceipt, receiptPayment, receiptsTitle, receiptTitle, jobLabel, rowJobs, rowReceipt, rowState, statementRowCount } from './jobTree';
import { formatHourMinute } from './jobTime';
import { plural, progressText, rowStatus, STATE_LABELS } from './rowText';
import type { ListedRun } from './runGroups';
import type { JobReceipt } from './types/job.types';

/** The words for a run's own line: what it did, where it came from and when. */

/** What became of a finished batch. `items` is already counted, like "3 emails". */
function outcomeTitle(items: string, attention: number, created: number): string {
  if (attention > 0) return `${attention} of ${items} need${attention === 1 ? 's' : ''} attention`;
  if (created > 0) return `${plural(created, 'transaction', 'transactions')} from ${items}`;
  return `${items}, no transactions`;
}

/** A statement upload, or a day's uploads, as the run's headline. */
function statementTitle(run: ListedRun, attention: number): string {
  if (run.rows.length > 1) {
    const statements = plural(run.rows.length, 'statement', 'statements');
    if (run.active) return `Reading ${statements}`;
    if (attention > 0) return `${attention} of ${statements} need${attention === 1 ? 's' : ''} attention`;
    const empty = run.rows.filter((row) => statementRowCount(row) === 0).length;
    if (empty === run.rows.length) return `No transactions found in ${statements}`;
    return empty > 0 ? `${statements} read, ${empty} with no transactions` : `${statements} read`;
  }
  const state = rowState(run.rows[0]);
  if (state === 'failed') return "Couldn't read the statement";
  if (state === 'retrying') return 'Reading the statement, trying again';
  if (state === 'cancelled') return 'Statement cancelled';
  if (run.active) return run.doing === 'Saving' ? 'Saving the statement' : 'Reading the statement';
  const count = statementRowCount(run.rows[0]);
  if (count === 0) return 'No transactions found in the statement';
  return count === undefined
    ? 'Statement read'
    : `${plural(count, 'transaction', 'transactions')} read from a statement`;
}

export function runTitle(run: ListedRun, attention: number, created: number): string {
  if (run.kind === 'statement') return statementTitle(run, attention);
  if (run.kind === 'receipt') {
    if (run.rows.length === 1) return receiptTitle(run.rows[0]);
    return isAttachedReceipt(run.rows[0]) ? receiptsTitle(run.rows) : billsTitle(run.rows);
  }
  if (isCleanupRow(run.rows[0])) return cleanupTitle(run.rows);
  if (run.kind === 'other') return jobLabel(run.root.type) + (run.rows.length > 1 ? `, ${run.rows.length} times` : '');
  if (run.kind === 'message') {
    if (!run.startedAt) return run.doing ?? rowStatus(run.rows[0]);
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

/** What a run of one row is doing now, like "choosing categories". */
function live(run: ListedRun): string | null {
  const text = progressText(rowJobs(run.rows[0]).find((job) => job.status === 'running')?.progress);
  return text && text[0].toUpperCase() + text.slice(1);
}

/** When it ran. The day is in the heading above the row. */
export function runTime(run: ListedRun): string {
  const last = formatHourMinute(run.root.createdAt);
  const first = run.startedAt ? formatHourMinute(run.startedAt) : last;
  return first === last ? last : `${first} – ${last}`;
}

/** What a bill's row says while there's no payment to name. */
const BILL_NOTES: Partial<Record<JobReceipt['status'], string>> = {
  removed: 'Discarded, or its file was deleted',
  deleted: 'It was a transaction until you deleted that',
  private: 'Added by someone else in this budget',
};

/** Where a run came from, or what it's about. */
export function runMeta(run: ListedRun): string {
  const doing = live(run);
  if (run.kind === 'mailbox') return run.root.label || 'Mailbox';
  if (run.kind === 'statement') {
    return run.rows.length > 1 ? 'Statements' : [run.root.label || 'Statement', doing].filter(Boolean).join(' · ');
  }
  if (run.kind === 'message') {
    const source = { sms: 'SMS', api: 'API' }[run.root.source ?? ''] ?? 'Message';
    return run.startedAt || !run.root.label ? source : `${source} · ${run.root.label}`;
  }
  if (run.kind === 'receipt') {
    if (run.rows.length > 1) return isAttachedReceipt(run.rows[0]) ? 'On payments you already had' : 'Uploaded bills';
    const status = rowReceipt(run.rows[0])?.status;
    return [receiptPayment(run.rows[0]) ?? (status && BILL_NOTES[status]), doing].filter(Boolean).join(' · ');
  }
  return STATE_LABELS[rowState({ jobs: [run.root], children: [] })];
}
