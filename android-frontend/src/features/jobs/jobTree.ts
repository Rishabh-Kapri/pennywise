// Keep in step with react-frontend/src/features/jobs/jobTree.ts.
import { rupees } from '../transactions/split';
import type { JobEvent, JobReceipt, JobStatus, JobSummary, JobTree } from './types';

/** The message pipeline, in order. `doing` is shown while the step runs. */
export const MESSAGE_STEPS: { type: string; label: string; doing: string }[] = [
  { type: 'message.received', label: 'Check', doing: 'Checking' },
  { type: 'message.extract', label: 'Extract', doing: 'Extracting' },
  { type: 'message.verify', label: 'Verify', doing: 'Verifying' },
  { type: 'message.lookup', label: 'Memory', doing: 'Looking up' },
  { type: 'message.predict', label: 'Predict', doing: 'Predicting' },
  { type: 'transaction.create', label: 'Create', doing: 'Creating' },
  { type: 'pipeline.report', label: 'Report', doing: 'Reporting' },
  { type: 'transaction.learn', label: 'Learn', doing: 'Learning' },
];

/** A statement upload's jobs, in order. One fetched from email adds its own fetch and import jobs above. */
export const STATEMENT_STEPS: { type: string; label: string; doing: string }[] = [
  { type: 'statement.extract', label: 'Read', doing: 'Reading' },
  { type: 'statement.save', label: 'Save', doing: 'Saving' },
];

/** A bill's jobs, in order. A receipt that was on a payment already is only read. */
export const RECEIPT_STEPS: { type: string; label: string; doing: string }[] = [
  { type: 'receipt.read', label: 'Read', doing: 'Reading' },
  { type: 'receipt.save', label: 'Add', doing: 'Adding' },
];

const STEP_LABELS = new Map([
  ['mailbox.changed', 'Mailbox'],
  ['mailbox.backfill', 'Import'],
  ['statement.fetch', 'Fetch statement'],
  ['statement.import', 'Import statement'],
  ['bill.read', 'Read bill'],
  ['bill.save', 'Save bill'],
  ['refund.save', 'Save refund'],
  ['receipt.email', 'Read receipt'],
  ['receipt.match', 'Find its payment'],
  ['receipt.read', 'Read receipt'],
  ['receipt.save', 'Add bill'],
  ['jobs.prune', 'Clear old jobs'],
  ...MESSAGE_STEPS.map((step): [string, string] => [step.type, step.label]),
  ...STATEMENT_STEPS.map((step): [string, string] => [step.type, step.label]),
]);

export function isStatementRow(row: JobRow): boolean {
  return row.jobs[0]?.type === 'statement.extract';
}

/** A bill someone uploaded, or a receipt on a payment read for its split. */
export function isReceiptRow(row: JobRow): boolean {
  return row.jobs[0]?.type === 'receipt.read';
}

/** What became of a receipt row's bill, as it stands now. */
export function rowReceipt(row: JobRow): JobReceipt | undefined {
  return row.jobs.find((job) => job.receipt)?.receipt;
}

/** A receipt that was on a payment already. Many can be read at once. */
export const isAttachedReceipt = (row: JobRow): boolean => isReceiptRow(row) && rowReceipt(row)?.status === 'attached';

/** The payment a receipt or a bill is on: "Platinum Store · ₹255". */
export function receiptPayment(row: JobRow): string | null {
  const payment = rowReceipt(row)?.payment;
  return payment ? [payment.payee, rupees(payment.amount)].filter(Boolean).join(' · ') : null;
}

/** Several receipts read on a day, as one headline. */
export function receiptsTitle(rows: JobRow[]): string {
  const states = rows.map(rowState);
  const failed = states.filter((state) => state === 'failed' || state === 'retrying').length;
  const done = states.filter((state) => state === 'done').length;
  if (states.some((state) => state === 'running' || state === 'queued')) return `Reading ${rows.length} receipts, ${done} done`;
  if (failed > 0) return `${failed} of ${rows.length} receipts need${failed === 1 ? 's' : ''} attention`;
  return `${rows.length} receipts read`;
}

const BILL_ENDS: Partial<Record<JobReceipt['status'], string>> = {
  added: 'added',
  matched: 'attached to payments',
  removed: 'removed',
  deleted: 'with a deleted transaction',
};

/** A day's finished bills, as one headline: "4 bills: 2 attached to payments, 2 removed". */
export function billsTitle(rows: JobRow[]): string {
  const ends = new Map<string, number>();
  for (const row of rows) {
    const end = rowState(row) === 'cancelled' ? 'cancelled' : (BILL_ENDS[rowReceipt(row)?.status ?? 'reading'] ?? 'read');
    ends.set(end, (ends.get(end) ?? 0) + 1);
  }
  if (ends.size === 1) return `${rows.length} bills ${[...ends.keys()][0]}`;
  return `${rows.length} bills: ${[...ends].map(([end, count]) => `${count} ${count === 1 ? end.replace('to payments', 'to a payment') : end}`).join(', ')}`;
}

/** What a run's rows that ended alike are called, where the usual words don't fit. */
export function sectionTitle(run: Pick<JobRun, 'kind' | 'rows'>, group: EmailGroup): string | null {
  if (group !== 'created' && group !== 'skipped') return null;
  const done = group === 'created';
  if (run.kind === 'statement') return done ? 'Statements read' : 'No transactions found';
  if (run.kind === 'other') return 'Done';
  if (run.kind !== 'receipt') return null;
  if (run.rows.every(isAttachedReceipt)) return 'Receipts read';
  return done ? 'Added or attached' : 'Nothing added';
}

/** What a receipt row is, for its title. */
export function receiptTitle(row: JobRow): string {
  const receipt = rowReceipt(row);
  const thing = receipt?.status === 'attached' ? 'receipt' : 'bill';
  const state = rowState(row);
  if (state === 'failed') return row.jobs.some((job) => job.type === 'receipt.save') ? "Couldn't add the bill" : `Couldn't read the ${thing}`;
  if (state === 'cancelled') return `Reading the ${thing} was cancelled`;
  if (state !== 'done') return row.jobs.some((job) => job.type === 'receipt.save') ? 'Adding the bill' : `Reading the ${thing}`;
  switch (receipt?.status) {
    case 'added':
      return 'Bill added as a transaction';
    case 'matched':
      return 'Bill attached to a payment';
    case 'waiting':
      return 'Bill needs you to finish it';
    case 'removed':
      return 'Bill removed';
    case 'deleted':
      return 'Bill read, transaction deleted';
    default:
      return `${thing === 'receipt' ? 'Receipt' : 'Bill'} read`;
  }
}

/** What happened to a finished receipt row, in a sentence. */
export function receiptReason(row: JobRow): string {
  const receipt = rowReceipt(row);
  const items = receipt?.items;
  const read = (thing: string) =>
    items ? `Read ${items} ${items === 1 ? 'item' : 'items'} from the ${thing}` : `Read the ${thing}`;
  switch (receipt?.status) {
    case 'added':
      return `${read('bill')} and added a transaction for it.`;
    case 'matched':
      return `${read('bill')}. The payment was already here, so the bill was attached to it.`;
    case 'waiting':
      return `${receipt.problem ?? 'Something on the bill is missing.'} Finish it at the top of Transactions.`;
    case 'removed':
      return 'The bill was removed since, so there is nothing more to show.';
    case 'deleted':
      return `${read('bill')}. Its transaction has been deleted since.`;
    case 'private':
      return 'Someone else in this budget added this bill.';
    case 'attached':
      return items === 0
        ? "No items were found on this payment's receipt."
        : `${read('receipt')}. The payment shows how it could be split.`;
    default:
      return 'The bill was read.';
  }
}

/** The scheduled clearing of old finished jobs. */
export function isCleanupRow(row: JobRow): boolean {
  return row.jobs[0]?.type === 'jobs.prune';
}

/** How many jobs these cleanups cleared, or undefined when none of them say. */
function clearedCount(rows: JobRow[]): number | undefined {
  const counts = rows.flatMap((row) => row.jobs[0]?.clearedJobs ?? []);
  return counts.length > 0 ? counts.reduce((sum, count) => sum + count, 0) : undefined;
}

/** A cleanup, or a day's cleanups, as one headline. */
export function cleanupTitle(rows: JobRow[]): string {
  const states = rows.map(rowState);
  if (states.includes('failed')) return "Couldn't clear old jobs";
  if (states.includes('retrying')) return 'Clearing old jobs, trying again';
  if (states.some((state) => state === 'running' || state === 'queued')) return 'Clearing old jobs';
  if (states.every((state) => state === 'cancelled')) return 'Clearing old jobs was cancelled';
  const count = clearedCount(rows);
  if (count === undefined) return 'Old jobs cleared';
  return count === 0 ? 'No old jobs to clear' : `${count} old ${count === 1 ? 'job' : 'jobs'} cleared`;
}

/** What a finished cleanup did, in a sentence. */
export function cleanupReason(row: JobRow): string {
  return clearedCount([row]) === 0
    ? 'No finished job was old enough to clear.'
    : 'The copies of messages kept by old finished jobs were removed. Your transactions, bills, statements and receipts stay.';
}

/** How many rows a statement's read found, once it has finished. */
export function statementRowCount(row: JobRow): number | undefined {
  return row.jobs[0]?.statementRows;
}

export function jobLabel(type: string): string {
  return STEP_LABELS.get(type) ?? type;
}

/** Which way a job is going, as one word the UI can style. */
export type JobState = 'done' | 'running' | 'queued' | 'retrying' | 'failed' | 'cancelled';

export function jobState(job: { status: JobStatus; attempt: number }): JobState {
  switch (job.status) {
    case 'succeeded':
      return 'done';
    case 'running':
      return 'running';
    case 'queued':
      return job.attempt > 0 ? 'retrying' : 'queued';
    case 'dead':
      return 'failed';
    case 'cancelled':
      return 'cancelled';
  }
}

/** The user's own AI server was off, so the job waits for it instead of failing. */
export const waitingForServer = (job: { status: JobStatus; lastError?: string }): boolean =>
  job.status === 'queued' && !!job.lastError?.includes('AI_MODEL_UNREACHABLE');

/** A straight line of jobs, plus whatever it forks into. */
export interface JobRow {
  jobs: JobSummary[];
  children: JobRow[];
}

/**
 * Builds rows from a tree. A job with one child stays on its parent's row, so
 * a chain never indents. A new row starts only at a fork, or at a message
 * under a mailbox job, which always gets a row of its own.
 */
export function buildRows(tree: JobTree): JobRow | null {
  const root = tree.jobs.find((job) => job.id === tree.rootId) ?? tree.jobs[0];
  if (!root) return null;

  const byParent = new Map<string, JobSummary[]>();
  for (const job of tree.jobs) {
    if (!job.parentId) continue;
    byParent.set(job.parentId, [...(byParent.get(job.parentId) ?? []), job]);
  }

  const buildRow = (start: JobSummary): JobRow => {
    const jobs = [start];
    let current = start;
    for (;;) {
      const next = byParent.get(current.id) ?? [];
      if (next.length !== 1 || next[0].type === 'message.received') {
        return { jobs, children: next.map(buildRow) };
      }
      jobs.push(next[0]);
      current = next[0];
    }
  };
  return buildRow(root);
}

export function rowJobs(row: JobRow): JobSummary[] {
  return [...row.jobs, ...row.children.flatMap(rowJobs)];
}

/** The state of a row: a failure wins, then work in progress. */
export function rowState(row: JobRow): JobState {
  const states = rowJobs(row).map(jobState);
  for (const state of ['failed', 'retrying', 'running', 'queued', 'cancelled'] as const) {
    if (states.includes(state)) return state;
  }
  return 'done';
}

/** How a message ended, from its report job's label. */
export function rowOutcome(row: JobRow): string | null {
  // A bill or a refund forks: saving it, and the report beside that.
  return rowJobs(row).find((job) => job.type === 'pipeline.report')?.label ?? null;
}

/**
 * How a message can end: the `pipeline.report` label cipher writes. `stopped`
 * marks an end without a transaction it should have had.
 */
const OUTCOMES: Record<string, { label: string; reason: string; stopped?: boolean }> = {
  not_transaction: { label: 'Not a transaction', reason: "The check decided this email isn't a transaction." },
  unverified: {
    label: 'Not verified',
    reason: "Marked as a transaction, but it couldn't be verified.",
    stopped: true,
  },
  no_prediction: {
    label: 'No category found',
    reason: "Couldn't work out a payee and category for it.",
    stopped: true,
  },
  needs_review: {
    label: 'Needs review',
    reason: 'A step was not sure about this email, so it is waiting for you.',
    stopped: true,
  },
  transaction_created: { label: 'Transaction created', reason: 'A transaction was created from this email.' },
  transaction_duplicate: {
    label: 'Already added',
    reason: 'This matches a transaction that already exists, so nothing new was added.',
  },
  bill: { label: 'Bill', reason: 'It asks for a payment, so it was added to Upcoming bills.' },
  refund: {
    label: 'Refund on its way',
    reason: 'A shop says money is coming back. Say whether to expect it under Money owed to me.'
  },
  receipt: {
    label: 'Receipt read',
    reason: 'What you bought goes on the payment it belongs to. Until that arrives it waits in Settings → Documents.',
  },
  statement: { label: 'Statement', reason: 'A statement email: its PDF was sent to Reconcile to be read.' },
};

export function outcomeLabel(outcome: string): string {
  return OUTCOMES[outcome]?.label ?? outcome;
}

export function outcomeReason(outcome: string): string | undefined {
  return OUTCOMES[outcome]?.reason;
}

function isStoppedOutcome(outcome: string | null): boolean {
  return Boolean(outcome && OUTCOMES[outcome]?.stopped);
}

/** A row for one message (an email, SMS or API call). */
export function isMessageRow(row: JobRow | null | undefined): boolean {
  return row?.jobs[0]?.type === 'message.received';
}

/** A statement job finished, so statement screens should reload. */
export function isStatementJob(type: string | undefined): boolean {
  return Boolean(type?.startsWith('statement.'));
}

/** A job reading a receipt or an added bill moved on, so their screens should reload. */
export function isReceiptJob(type: string | undefined): boolean {
  return ['receipt.read', 'receipt.save', 'receipt.match'].includes(type ?? '');
}

/** The pipeline ended this message on purpose, so there's no failed job to retry. */
export function isStopped(row: JobRow): boolean {
  return rowState(row) === 'done' && isStoppedOutcome(rowOutcome(row));
}

/** A step wasn't sure, so the message is waiting for a person. */
export function isParked(row: JobRow): boolean {
  return rowState(row) === 'done' && rowOutcome(row) === 'needs_review';
}

/** A message whose run has ended, whatever it came to. One in Review is run again from there. */
export function canRunAgain(row: JobRow): boolean {
  return isMessageRow(row) && rowState(row) === 'done' && rowOutcome(row) !== null && !isParked(row);
}

export type StepState = 'done' | 'running' | 'queued' | 'retrying' | 'failed' | 'stopped' | 'skipped' | 'pending';

export interface MessageStep {
  label: string;
  state: StepState;
  job?: JobSummary;
}

/**
 * Every visible step of a message. A step before the last one that ran but with
 * no job of its own was skipped (a memory hit skips Predict). The report isn't
 * shown: it's bookkeeping, not something that happens to the email.
 */
export function messageSteps(row: JobRow): MessageStep[] {
  const known = new Map(row.jobs.map((job) => [job.type, job]));
  // Learn only shows once it has a job: a message that stopped early never learns.
  const steps = MESSAGE_STEPS.filter(
    (step) => step.type !== 'pipeline.report' && (step.type !== 'transaction.learn' || known.has(step.type)),
  );
  const lastRan = steps.reduce((last, step, index) => (known.has(step.type) ? index : last), -1);
  const stopped = isStoppedOutcome(rowOutcome(row));

  return steps.map(({ type, label }, index) => {
    const job = known.get(type);
    if (!job) return { label, state: index < lastRan ? 'skipped' : 'pending' };

    const state = jobState(job);
    // The job ran, but found the transaction already there.
    if (state === 'done' && type === 'transaction.create' && rowOutcome(row) === 'transaction_duplicate') {
      return { label, state: 'skipped', job };
    }
    if (state === 'cancelled' || (state === 'done' && stopped && index === lastRan)) {
      return { label, state: 'stopped', job };
    }
    return { label, state, job };
  });
}

/** A statement's or a bill's steps: each one done, running, failed or still to come. */
export function shortSteps(row: JobRow): MessageStep[] {
  const known = new Map(rowJobs(row).map((job) => [job.type, job]));
  return (isReceiptRow(row) ? RECEIPT_STEPS : STATEMENT_STEPS).map(({ type, label }) => {
    const job = known.get(type);
    if (!job) return { label, state: 'pending' };
    const state = jobState(job);
    // The job ran, but what it read can't be added without the user.
    const unadded = state === 'done' && type === 'receipt.save' && ['waiting', 'removed'].includes(rowReceipt(row)?.status ?? '');
    return { label, state: state === 'cancelled' || unadded ? 'stopped' : state, job };
  });
}

/** The step a message ended on, for "Stopped at Verify". */
export function lastStepLabel(row: JobRow): string {
  const last = [...row.jobs].reverse().find((job) => job.type !== 'pipeline.report');
  return last ? jobLabel(last.type) : '';
}

/** The job that explains a row: what's failing, else how it ended. */
export function focusJob(row: JobRow): JobSummary {
  return (
    row.jobs.find((job) => ['failed', 'retrying'].includes(jobState(job))) ??
    rowJobs(row).find((job) => job.type === 'pipeline.report') ??
    row.jobs[row.jobs.length - 1]
  );
}

/** The last job that carries the message, with everything read from it up to there. */
export function carrierJob(row: JobRow): JobSummary | undefined {
  return [...row.jobs].reverse().find((job) => job.type.startsWith('message.') || job.type === 'transaction.create');
}

export type EmailGroup = 'attention' | 'active' | 'created' | 'skipped' | 'cancelled';

export function emailGroup(row: JobRow): EmailGroup {
  const state = rowState(row);
  if (state === 'failed' || state === 'retrying') return 'attention';
  if (state === 'running' || state === 'queued') return 'active';
  if (state === 'cancelled') return 'cancelled';

  // A statement read without errors has its rows waiting to be reviewed,
  // unless it found none.
  if (isStatementRow(row)) return statementRowCount(row) === 0 ? 'skipped' : 'created';
  if (isReceiptRow(row)) {
    const status = rowReceipt(row)?.status;
    if (status === 'waiting') return 'attention';
    return status === 'added' || status === 'matched' ? 'created' : 'skipped';
  }
  const outcome = rowOutcome(row);
  if (outcome === 'transaction_created') return 'created';
  return isStoppedOutcome(outcome) ? 'attention' : 'skipped';
}

/** One top-level job: a mailbox sync with its emails, or a job on its own. */
export interface JobRun {
  id: string;
  root: JobSummary;
  kind: 'mailbox' | 'message' | 'statement' | 'receipt' | 'other';
  /** The rows a person cares about: emails, plus the sync itself if it broke. */
  rows: JobRow[];
  emailCount: number;
  finished: number;
  /** Still fetching, so the number of emails isn't known yet. */
  reading: boolean;
  active: boolean;
  /** What most of the work is doing now, like "Checking". */
  doing: string | null;
}

/** Jobs that fan out into one message.received per email. */
const MAILBOX_JOBS = ['mailbox.changed', 'mailbox.backfill'];

export function isMailboxJob(type: string): boolean {
  return MAILBOX_JOBS.includes(type);
}

const ACTIVE_STATES: JobState[] = ['running', 'queued', 'retrying'];

/** What the running job among these is doing, like "Checking". */
export function currentStep(jobs: JobSummary[]): string | null {
  const running = jobs.find((job) => jobState(job) === 'running');
  return [...MESSAGE_STEPS, ...STATEMENT_STEPS, ...RECEIPT_STEPS].find((step) => step.type === running?.type)?.doing ?? null;
}

export function buildRun(tree: JobTree): JobRun | null {
  const row = buildRows(tree);
  if (!row) return null;

  const root = row.jobs[0];
  const jobs = rowJobs(row);
  const active = jobs.some((job) => ACTIVE_STATES.includes(jobState(job)));
  const base = { id: tree.rootId, root, active, doing: currentStep(jobs) };

  if (!isMailboxJob(root.type)) {
    return {
      ...base,
      kind: root.type === 'message.received' ? 'message' : isStatementRow(row) ? 'statement' : isReceiptRow(row) ? 'receipt' : 'other',
      rows: [row],
      // Statements count too, so a day's statements fold into one row.
      emailCount: root.type === 'message.received' || isStatementRow(row) ? 1 : 0,
      finished: active ? 0 : 1,
      reading: false,
    };
  }

  const rootState = jobState(root);
  const brokenSync = rootState === 'failed' || rootState === 'retrying';
  return {
    ...base,
    kind: 'mailbox',
    rows: [...(brokenSync ? [{ jobs: row.jobs, children: [] }] : []), ...row.children],
    emailCount: row.children.length,
    finished: row.children.filter((child) => {
      const state = rowState(child);
      return state !== 'running' && state !== 'queued' && state !== 'retrying';
    }).length,
    reading: rootState === 'running' || rootState === 'queued',
  };
}

export interface JobAttempt {
  startedAt: string;
  actor: string;
  /** Null while it runs, or if it ended without saving a result. */
  end: JobEvent | null;
  durationMs: number | null;
}

/**
 * Groups a job's history into attempts. Attempts are split on `claimed` rather
 * than the attempt number, because a manual retry starts the numbers again.
 */
export function buildAttempts(events: JobEvent[]): JobAttempt[] {
  const attempts: JobAttempt[] = [];
  for (const event of events) {
    if (event.type === 'claimed') {
      attempts.push({
        startedAt: event.createdAt,
        actor: event.actor,
        end: null,
        durationMs: null,
      });
      continue;
    }
    const open = attempts.at(-1);
    if (!open || open.end) continue;
    if (event.type === 'completed' || event.type === 'retry_scheduled' || event.type === 'dead') {
      open.end = event;
      open.durationMs = event.durationMs ?? new Date(event.createdAt).getTime() - new Date(open.startedAt).getTime();
    }
  }
  return attempts;
}
