import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { useHeader } from '@/components/layout/slots';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { LoadingState, errorMessage, explainError, toast } from '@/utils';
import {
  ArrowRight,
  ArrowSquareOut,
  ArrowsClockwise,
  CaretDown,
  CaretRight,
  CheckCircle,
  CircleNotch,
  Copy,
  EnvelopeSimple,
  FileText,
  MagnifyingGlass,
  Prohibit,
  Tray,
  Warning,
  X,
} from '@phosphor-icons/react';
import { AnimatePresence, MotionConfig, motion } from 'framer-motion';
import { useEffect, useRef, useMemo, useState, type ReactNode } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { JOBS_MAX_LIMIT, JOBS_PAGE_SIZE, fetchJobDetail, fetchJobs, jobDetailsCleared, jobFiltersChanged, retryFailedJobs, runJobAction } from '@/features/jobs/store/jobSlice';
import {
  buildAttempts,
  buildRun,
  currentStep,
  emailGroup,
  focusJob,
  isMailboxJob,
  isParked,
  isReceiptRow,
  isStatementRow,
  canRunAgain,
  isStopped,
  jobLabel,
  jobState,
  lastStepLabel,
  messageSteps,
  receiptReason,
  receiptTitle,
  rowJobs,
  rowOutcome,
  rowReceipt,
  outcomeLabel,
  outcomeReason,
  isMessageRow,
  rowState,
  shortSteps,
  statementRowCount,
  waitingForServer,
  type EmailGroup,
  type JobRow,
  type JobRun,
  type JobState,
  type MessageStep,
} from '../jobTree';
import { mergeBySource, splitByDay, type ListedRun } from '../runGroups';
import type { JobDetail, JobProgress, JobSummary, MessageReview, MessageStepResult } from '../types/job.types';
import { Button, Select, buttonClassName } from '@/components/common';
import styles from './Jobs.module.css';
import { formatAgo, formatTime } from '../jobTime';
import { PipelineView } from './PipelineView';
import { ScheduleView } from './ScheduleView';
import { ReviewView } from './ReviewView';
import { messagePrefill } from '../messagePrefill';
import { RowCost, UsageReceipt } from './UsageReceipt';
import { MessageReviewPanel } from './MessageReviewPanel';

const LIVE_RELOAD_MS = 1500;

/** Days on screen at first, and how many more each "Show older" adds. */
const DAYS_PER_STEP = 3;

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const STATE_LABELS: Record<JobState, string> = {
  done: 'Done',
  running: 'Running',
  queued: 'Queued',
  retrying: 'Retrying',
  failed: 'Failed',
  cancelled: 'Cancelled',
};

type ShowFilter = 'all' | 'attention' | 'active' | 'created' | 'skipped';

const SHOW_OPTIONS: { value: ShowFilter; label: string }[] = [
  { value: 'all', label: 'Any status' },
  { value: 'attention', label: 'Needs attention' },
  { value: 'active', label: 'In progress' },
  { value: 'created', label: 'Completed' },
  { value: 'skipped', label: 'No new transaction' },
];

/** What a run came from, for the "show only" filter. */
type SourceFilter = 'all' | 'email' | 'message' | 'statement';

const SOURCE_OPTIONS: { value: SourceFilter; label: string }[] = [
  { value: 'all', label: 'Everything' },
  { value: 'email', label: 'Emails' },
  { value: 'message', label: 'SMS and API' },
  { value: 'statement', label: 'Statements' },
];

/** Jobs that are neither a message nor a statement only show under Everything. */
function runSource(run: JobRun): SourceFilter | null {
  if (run.kind === 'mailbox') return 'email';
  if (run.kind === 'statement') return 'statement';
  if (run.kind === 'message') return ['sms', 'api'].includes(run.root.source ?? '') ? 'message' : 'email';
  return null;
}

const SECTIONS: { group: EmailGroup; title: string; icon: ReactNode; openByDefault: boolean }[] = [
  { group: 'attention', title: 'Needs attention', icon: <Warning size={16} weight="fill" />, openByDefault: true },
  {
    group: 'created',
    title: 'Transactions created',
    icon: <CheckCircle size={16} weight="fill" />,
    openByDefault: true,
  },
  { group: 'active', title: 'In progress', icon: <CircleNotch size={16} />, openByDefault: false },
  { group: 'skipped', title: 'No new transaction', icon: <Tray size={16} />, openByDefault: false },
  { group: 'cancelled', title: 'Cancelled', icon: <Prohibit size={16} />, openByDefault: false },
];

const EASE_OUT = [0.22, 1, 0.36, 1] as const;

function formatClock(dateString: string): string {
  return new Date(dateString).toLocaleTimeString(undefined, {
    hour: 'numeric',
    minute: '2-digit',
    second: '2-digit',
  });
}

function formatHourMinute(dateString: string): string {
  return new Date(dateString).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
}

function dayLabel(dateString: string): string {
  const date = new Date(dateString);
  const yesterday = new Date();
  yesterday.setDate(yesterday.getDate() - 1);
  if (date.toDateString() === new Date().toDateString()) return 'Today';
  if (date.toDateString() === yesterday.toDateString()) return 'Yesterday';
  return date.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
}

function formatDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m ${Math.round((ms % 60_000) / 1000)}s`;
}

function plural(count: number, one: string, many: string): string {
  return `${count} ${count === 1 ? one : many}`;
}

function rowTitle(row: JobRow): string {
  const first = row.jobs[0];
  if (first.type === 'mailbox.backfill') return 'Reading the chosen emails';
  if (first.type === 'mailbox.changed') return 'Reading the mailbox';
  if (isStatementRow(row)) return first.label || `Statement from ${formatHourMinute(first.createdAt)}`;
  if (isReceiptRow(row)) return receiptTitle(row);
  return first.label || jobLabel(first.type);
}

/** The short status on the right of a row. */
function rowStatus(row: JobRow): string {
  const state = rowState(row);
  if (state !== 'done') return STATE_LABELS[state];
  const outcome = rowOutcome(row);
  return outcome ? outcomeLabel(outcome) : STATE_LABELS.done;
}

/** Only shown on rows that need attention; the section explains the others. */
function rowSubtitle(row: JobRow): string {
  const verbs: Partial<Record<JobState, string>> = { failed: 'Failed at', retrying: 'Retrying' };
  const stopped = isParked(row) ? 'Waiting at' : 'Stopped at';
  return `${verbs[rowState(row)] ?? stopped} ${lastStepLabel(row)}`;
}

/** Why a row ended up where it did, in a sentence. */
function rowReason(row: JobRow, reason?: string): string {
  const job = focusJob(row);
  const state = jobState(job);
  const step = lastStepLabel(row);
  if (waitingForServer(job)) return "Your AI server isn't answering. This runs when it's back, and waits up to two days.";
  if (state === 'failed') return `${step} failed after ${plural(job.attempt, 'attempt', 'attempts')}.`;
  if (state === 'retrying') {
    return `${step} failed. Trying again, attempt ${job.attempt + 1} of ${job.maxAttempts}.`;
  }
  if (isReceiptRow(row) && rowState(row) === 'done') return receiptReason(row);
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

/** The email a pipeline job carries: on its own, or under `message`. */
function jobMessage(detail?: JobDetail): { sender?: string; receivedAt?: string; reason?: string } {
  if (!detail?.payload || typeof detail.payload !== 'object') return {};
  const payload = detail.payload as {
    message?: { sender?: string; receivedAt?: string };
    sender?: string;
    receivedAt?: string;
    reason?: string;
  };
  const message = payload.message ?? payload;
  return { sender: message.sender, receivedAt: message.receivedAt, reason: payload.reason };
}

/** What a parked message's report carries for the person reviewing it. */
function jobReview(detail?: JobDetail): MessageReview | undefined {
  if (!detail?.payload || typeof detail.payload !== 'object') return undefined;
  return (detail.payload as { review?: MessageReview }).review;
}

/** One stroke of a step icon, drawn in when the step reaches this state. */
function DrawnPath({ d, delay }: { d: string; delay: number }) {
  return (
    <motion.path
      d={d}
      fill="none"
      stroke="currentColor"
      strokeWidth={2.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      initial={{ pathLength: 0 }}
      animate={{ pathLength: 1 }}
      transition={{ duration: 0.3, delay, ease: 'easeOut' }}
    />
  );
}

function StepNode({ state, index }: { state: MessageStep['state']; index: number }) {
  const delay = index * 0.07;
  const settled = ['done', 'failed', 'stopped', 'skipped'].includes(state);
  return (
    <motion.span
      key={state}
      className={styles.node}
      initial={settled ? { scale: 0.5, opacity: 0 } : false}
      animate={{ scale: 1, opacity: 1 }}
      transition={{ type: 'spring', stiffness: 420, damping: 22, delay }}
    >
      {settled && (
        <svg viewBox="0 0 16 16" width={12} height={12} aria-hidden>
          {state === 'done' && <DrawnPath d="M3.5 8.5 6.8 11.5 12.5 4.8" delay={delay + 0.08} />}
          {state === 'skipped' && <DrawnPath d="M4 8H12" delay={delay + 0.08} />}
          {(state === 'failed' || state === 'stopped') && (
            <>
              <DrawnPath d="M4.5 4.5 11.5 11.5" delay={delay + 0.08} />
              <DrawnPath d="M11.5 4.5 4.5 11.5" delay={delay + 0.2} />
            </>
          )}
        </svg>
      )}
    </motion.span>
  );
}

/** The pipeline as one track: it fills to the current step, and a light runs on from there. */
function StepLine({ steps }: { steps: MessageStep[] }) {
  const reached = steps.reduce((last, step, index) => (['pending', 'queued'].includes(step.state) ? last : index), 0);
  const working = steps.findIndex((step) => step.state === 'running' || step.state === 'retrying');
  const hasStopped = steps.some((step) => step.state === 'failed' || step.state === 'stopped');
  const share = 100 / steps.length;

  return (
    <ol className={styles.track} style={{ gridTemplateColumns: `repeat(${steps.length}, minmax(0, 1fr))` }}>
      <li aria-hidden className={styles.rail} style={{ left: `${share / 2}%`, right: `${share / 2}%` }}>
        <motion.span
          className={`${styles.railFill} ${hasStopped ? styles.railFillStopped : ''}`}
          initial={{ scaleX: 0 }}
          animate={{ scaleX: reached / (steps.length - 1) }}
          transition={{ duration: 0.5, ease: EASE_OUT }}
        />
      </li>
      {working >= 0 && working < steps.length - 1 && (
        <li aria-hidden className={styles.comet} style={{ left: `${share * (working + 0.5)}%`, width: `${share}%` }} />
      )}
      {steps.map((step, index) => (
        <li key={step.label} className={`${styles.step} ${styles[`step_${step.state}`]}`}>
          <StepNode state={step.state} index={index} />
          <span className={styles.stepLabel}>{step.label}</span>
        </li>
      ))}
    </ol>
  );
}

function JsonSection({ title, value }: { title: string; value: unknown }) {
  const [open, setOpen] = useState(false);
  if (value === undefined || value === null) return null;
  return (
    <div>
      <Button variant="ghost" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? <CaretDown size={14} /> : <CaretRight size={14} />}
        {title}
      </Button>
      {open && <pre className={styles.json}>{JSON.stringify(value, null, 2)}</pre>}
    </div>
  );
}

function JobTechnical({ detail }: { detail: JobDetail }) {
  const dispatch = useAppDispatch();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const busy = useAppSelector((state) => state.jobs.actingJobId === detail.id);
  const attempts = useMemo(() => buildAttempts(detail.events), [detail.events]);
  const stepResult = detail.result as MessageStepResult | null | undefined;

  const cancel = async () => {
    try {
      await dispatch(runJobAction({ id: detail.id, action: 'cancel' })).unwrap();
      toast.success('Job cancelled');
    } catch (err) {
      toast.error("Couldn't cancel job", { description: errorMessage(err, 'Please try again.') });
    }
  };

  const copyId = async () => {
    try {
      await navigator.clipboard.writeText(detail.id);
      toast.success('Job ID copied');
    } catch {
      toast.error("Couldn't copy the job ID");
    }
  };

  return (
    <div className={styles.technicalBody}>
      <div className={styles.attempts}>
        {attempts.length === 0 && (
          <span className={styles.muted}>
            {detail.private
              ? "It's about something private, so its details aren't shown."
              : detail.status === 'queued' && detail.attempt === 0
                ? 'Not started yet.'
                : 'No history was kept.'}
          </span>
        )}
        {attempts.map((attempt, index) => (
          <div key={attempt.startedAt} className={styles.attempt}>
            <span className={styles.attemptLine}>
              Attempt {index + 1}
              <span className={styles.muted}>
                {formatClock(attempt.startedAt)}
                {attempt.durationMs !== null && ` · ${formatDuration(attempt.durationMs)}`}
              </span>
              {attempt.end && attempt.end.type !== 'completed' && <span className={styles.bad}>Failed</span>}
            </span>
            {attempt.end?.error && <p className={styles.errorText}>{attempt.end.error}</p>}
          </div>
        ))}
      </div>

      <JsonSection title="Input" value={detail.payload} />
      <JsonSection title="Output" value={stepResult?.output ?? detail.result} />

      <dl className={styles.facts}>
        <dt>Job</dt>
        <dd>
          {detail.type} on {detail.queue}
        </dd>
        {progressText(detail.progress) && (
          <>
            <dt>Progress</dt>
            <dd>{progressText(detail.progress)}</dd>
          </>
        )}
        {stepResult?.nextJobType && (
          <>
            <dt>Next step</dt>
            <dd>{jobLabel(stepResult.nextJobType)}</dd>
          </>
        )}
        {detail.lockedBy && (
          <>
            <dt>Worker</dt>
            <dd>{detail.lockedBy}</dd>
          </>
        )}
        {detail.originService && (
          <>
            <dt>Started by</dt>
            <dd>{detail.originService}</dd>
          </>
        )}
        {detail.correlationId && (
          <>
            <dt>Correlation ID</dt>
            <dd>{detail.correlationId}</dd>
          </>
        )}
      </dl>

      <div className={styles.actions}>
        {!isDemoUser && detail.status === 'queued' && (
          <Button variant="secondary" disabled={busy} onClick={cancel}>
            <Prohibit size={16} />
            Cancel job
          </Button>
        )}
        <Button variant="secondary" onClick={copyId}>
          <Copy size={16} />
          Copy job ID
        </Button>
      </div>
    </div>
  );
}

/** Sends a finished email or text through again, for one that was read wrongly or before Pennywise knew its kind. */
function RunAgain({ row }: { row: JobRow }) {
  const dispatch = useAppDispatch();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const actingJobId = useAppSelector((state) => state.jobs.actingJobId);
  const { id } = row.jobs[0];
  if (isDemoUser) return null;
  const run = async () => {
    try {
      await dispatch(runJobAction({ id, action: 'run-again' })).unwrap();
      toast.success('Running it again');
    } catch (err) {
      toast.error("Couldn't run it again", { description: errorMessage(err, 'Please try again.') });
    }
  };
  return (
    <div className={styles.openLinks}>
      <Button variant="secondary" disabled={actingJobId !== null} onClick={() => void run()}>
        <ArrowsClockwise size={16} className={actingJobId === id ? styles.spin : undefined} />
        Run again
      </Button>
    </div>
  );
}

/** What opening a row shows. It loads the jobs it needs, again after each refresh. */
function RowDetails({ row }: { row: JobRow }) {
  const dispatch = useAppDispatch();
  const details = useAppSelector((state) => state.jobs.details);
  const detailLoading = useAppSelector((state) => state.jobs.detailLoading);
  const updatedAt = useAppSelector((state) => state.jobs.updatedAt);
  const [technicalOpen, setTechnicalOpen] = useState(false);
  const [pickedId, setPickedId] = useState<string | null>(null);

  const focus = focusJob(row);
  const jobs = rowJobs(row);
  const shownId = pickedId && jobs.some((job) => job.id === pickedId) ? pickedId : focus.id;
  const summary = details[focus.id];
  const shown = details[shownId];
  const isMessage = isMessageRow(row);
  const { sender, receivedAt, reason } = jobMessage(summary);
  const parked = isParked(row);
  const review = parked ? jobReview(summary) : undefined;
  // the transactions this became, newest run's last
  const receipt = rowReceipt(row);
  const createdIds = receipt?.transactionId
    ? [receipt.transactionId]
    : jobs.flatMap((job) => (job.type === 'transaction.create' ? (job.transactionIds ?? []) : []));

  useEffect(() => {
    dispatch(fetchJobDetail(focus.id));
    if (shownId !== focus.id) dispatch(fetchJobDetail(shownId));
  }, [dispatch, focus.id, shownId, updatedAt]);

  return (
    <div className={styles.rowDetails}>
      {parked ? (
        <MessageReviewPanel
          reason={rowReason(row, reason)}
          sender={sender}
          receivedAt={receivedAt}
          review={review}
          loading={!summary}
        >
          <RowActions row={row} canContinue={Boolean(review?.resume)} />
        </MessageReviewPanel>
      ) : (
        <>
          {isMessage && <StepLine steps={messageSteps(row)} />}
          {(isStatementRow(row) || (isReceiptRow(row) && receipt?.status !== 'attached')) && <StepLine steps={shortSteps(row)} />}

          <div>
            <h4 className={styles.detailHeading}>What happened</h4>
            <p>{rowReason(row, reason)}</p>
            {createdIds.length > 0 && (
              <div className={styles.openLinks}>
                {createdIds.map((id, i) => (
                  <Link key={id} to={`/transactions/${id}`} className={buttonClassName()}>
                    <ArrowSquareOut size={16} />
                    {createdIds.length > 1 ? `Open transaction ${i + 1}` : 'Open transaction'}
                  </Link>
                ))}
              </div>
            )}
            {receipt?.status === 'waiting' && (
              <div className={styles.openLinks}>
                <Link to="/transactions" className={buttonClassName()}>
                  <ArrowRight size={16} />
                  Finish it
                </Link>
              </div>
            )}
            {/* A job that recovered keeps its last error; that's history, in technical details. */}
            {/* In words here; the error as the server wrote it is in technical details. */}
            {['failed', 'retrying'].includes(jobState(focus)) && !waitingForServer(focus) && focus.lastError && (
              <p className={styles.errorText}>
                {explainError(focus.lastError).title}
                {explainError(focus.lastError).detail && (
                  <span className={styles.errorWhy}>{explainError(focus.lastError).detail}</span>
                )}
              </p>
            )}
          </div>

          {sender && (
            <p className={styles.muted}>
              From {sender}
              {receivedAt && ` · Received ${formatTime(receivedAt)}`}
            </p>
          )}
          {canRunAgain(row) && !isStopped(row) && <RunAgain row={row} />}
        </>
      )}
      <UsageReceipt jobs={jobs} />
      {!summary && detailLoading === LoadingState.ERROR && (
        <p className={styles.muted}>Couldn't load the details of this job.</p>
      )}

      <div className={styles.actions}>
        <Button
          variant="ghost"
          size="sm"
          aria-expanded={technicalOpen}
          onClick={() => setTechnicalOpen(!technicalOpen)}
        >
          {technicalOpen ? <CaretDown size={14} /> : <CaretRight size={14} />}
          Technical details
        </Button>
      </div>

      {technicalOpen && (
        <div className={styles.technical}>
          {parked && isMessage && <StepLine steps={messageSteps(row)} />}
          {jobs.length > 1 && (
            <div className={styles.jobPicker} role="group" aria-label="Pipeline jobs">
              {jobs.map((job) => (
                <button
                  key={job.id}
                  type="button"
                  aria-pressed={job.id === shownId}
                  className={`${styles.jobPick} ${job.id === shownId ? styles.jobPickOn : ''}`}
                  onClick={() => setPickedId(job.id)}
                >
                  {jobLabel(job.type)}
                </button>
              ))}
            </div>
          )}
          {shown ? <JobTechnical detail={shown} /> : <p className={styles.muted}>Loading…</p>}
        </div>
      )}
    </div>
  );
}

/** What a person can do about a row that needs attention, without opening it. */
function RowActions({ row, canContinue = false }: { row: JobRow; canContinue?: boolean }) {
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const actingJobId = useAppSelector((state) => state.jobs.actingJobId);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const [preparing, setPreparing] = useState(false);

  const first = row.jobs[0];
  const dead = rowJobs(row).find((job: JobSummary) => job.status === 'dead');
  const stopped = isStopped(row);
  const parked = isParked(row);
  // Still retrying on its own, so there's nothing to decide yet.
  if (isDemoUser || (!dead && !stopped)) return null;

  const isMessage = first.type === 'message.received';
  const busy = preparing || actingJobId !== null;

  const act = async (
    id: string,
    action: 'retry' | 'run-again' | 'continue' | 'dismiss',
    done: string,
    failed: string,
  ) => {
    try {
      await dispatch(runJobAction({ id, action })).unwrap();
      toast.success(done);
    } catch (err) {
      toast.error(failed, { description: errorMessage(err, 'Please try again.') });
    }
  };

  const dismiss = () => {
    const question = parked
      ? "Mark this as not a transaction? It won't come back here, and importing it again won't bring it back."
      : isStatementRow(row)
        ? "Dismiss this statement's job? It won't come back here. The statement itself stays where it is."
        : isReceiptRow(row)
          ? "Dismiss this bill's job? It won't come back here. The bill itself stays where it is."
          : "Dismiss this email? It won't come back here, and importing it again won't bring it back.";
    if (!window.confirm(question)) return;
    void act(first.id, 'dismiss', 'Dismissed', "Couldn't dismiss it");
  };

  const createByHand = async () => {
    // The latest step of the message carries everything extracted so far.
    const source = [...row.jobs].reverse().find((job) => job.type !== 'pipeline.report') ?? first;
    setPreparing(true);
    try {
      const detail = await dispatch(fetchJobDetail(source.id)).unwrap();
      navigate('/transactions', {
        state: { prefill: messagePrefill(detail, accounts, payees), dismissJobId: first.id },
      });
    } catch (err) {
      toast.error("Couldn't read this email's details", { description: errorMessage(err, 'Please try again.') });
      setPreparing(false);
    }
  };

  return (
    <div className={styles.rowActions}>
      {dead && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={() => void act(dead.id, 'retry', 'Queued again', "Couldn't retry it")}
        >
          <ArrowsClockwise size={16} className={actingJobId === dead.id ? styles.spin : undefined} />
          Retry
        </Button>
      )}
      {parked && canContinue && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={() => void act(first.id, 'continue', 'Carrying on', "Couldn't continue it")}
        >
          <ArrowRight size={16} />
          Continue
        </Button>
      )}
      {stopped && !parked && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={() => void act(first.id, 'run-again', 'Running it again', "Couldn't run it again")}
        >
          <ArrowsClockwise size={16} className={actingJobId === first.id ? styles.spin : undefined} />
          Run again
        </Button>
      )}
      {isMessage && (
        <Button variant="secondary" disabled={busy} onClick={() => void createByHand()}>
          {parked ? 'Edit and create' : 'Create by hand'}
        </Button>
      )}
      {!isMailboxJob(first.type) && (
        <Button variant="ghost" size="sm" disabled={busy} onClick={dismiss}>
          {parked ? 'Not a transaction' : 'Dismiss'}
        </Button>
      )}
    </div>
  );
}

function EmailRow({ row, open, onToggle }: { row: JobRow; open: boolean; onToggle: () => void }) {
  const group = emailGroup(row);
  const full = group === 'attention';
  const statusClass = rowState(row) === 'failed' ? 'failed' : group;
  return (
    <motion.div
      layout="position"
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.25, ease: EASE_OUT }}
      className={`${styles.email} ${open ? styles.emailOpen : ''}`}
    >
      <button type="button" className={styles.emailRow} aria-expanded={open} onClick={onToggle}>
        <span className={styles.emailText}>
          <span className={styles.emailTitle}>{rowTitle(row)}</span>
          {full && <span className={styles.emailMeta}>{rowSubtitle(row)}</span>}
        </span>
        <RowCost jobs={rowJobs(row)} />
        {(full || group === 'active') && (
          <span className={`${styles.status} ${styles[`status_${statusClass}`]}`}>{rowStatus(row)}</span>
        )}
        <CaretRight size={16} className={`${styles.caret} ${open ? styles.caretOpen : ''}`} />
      </button>
      {full && !isParked(row) && <RowActions row={row} />}
      {open && <RowDetails row={row} />}
    </motion.div>
  );
}

interface RowListProps {
  openRowId: string | null;
  onToggle: (id: string) => void;
}

/** A number that rolls up when it changes. */
function RollingCount({ value }: { value: number }) {
  return (
    <span className={styles.roll}>
      <motion.span
        key={value}
        initial={{ y: '70%', opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ duration: 0.3, ease: EASE_OUT }}
      >
        {value}
      </motion.span>
    </span>
  );
}

function Section({
  group,
  title,
  icon,
  rows,
  defaultOpen,
  ...props
}: RowListProps & {
  group: EmailGroup;
  title: string;
  icon: ReactNode;
  rows: JobRow[];
  defaultOpen: boolean;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const hasOpenRow = rows.some((row) => row.jobs[0].id === props.openRowId);
  const open = userOpen ?? (defaultOpen || hasOpenRow);

  return (
    <motion.section
      layout="position"
      transition={{ duration: 0.25, ease: EASE_OUT }}
      className={`${styles.section} ${styles[`tone_${group}`]}`}
    >
      <button type="button" className={styles.sectionHeader} aria-expanded={open} onClick={() => setUserOpen(!open)}>
        <span className={`${styles.sectionIcon} ${group === 'active' ? styles.spinChild : ''}`}>{icon}</span>
        <span className={styles.sectionTitle}>{title}</span>
        <span className={styles.sectionCount}>
          <RollingCount value={rows.length} />
        </span>
        <CaretRight size={16} className={`${styles.caret} ${open ? styles.caretOpen : ''}`} />
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            className={styles.sectionBody}
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.25, ease: EASE_OUT }}
          >
            <AnimatePresence initial={false}>
              {rows.map((row) => (
                <EmailRow
                  key={row.jobs[0].id}
                  row={row}
                  open={props.openRowId === row.jobs[0].id}
                  onToggle={() => props.onToggle(row.jobs[0].id)}
                />
              ))}
            </AnimatePresence>
          </motion.div>
        )}
      </AnimatePresence>
    </motion.section>
  );
}

/** What this run did, so two syncs of the same mailbox read differently. */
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

function runTitle(run: ListedRun, attention: number, created: number): string {
  if (run.kind === 'statement') return statementTitle(run, attention);
  if (run.kind === 'receipt') return receiptTitle(run.rows[0]);
  if (run.kind === 'other') return jobLabel(run.root.type);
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

function runMeta(run: ListedRun): string {
  const spansTime = run.startedAt && formatHourMinute(run.startedAt) !== formatHourMinute(run.root.createdAt);
  // The day is in the heading above the row.
  const time = spansTime
    ? `${formatHourMinute(run.startedAt!)} – ${formatHourMinute(run.root.createdAt)}`
    : formatHourMinute(run.root.createdAt);
  if (run.kind === 'mailbox') return `${run.root.label || 'Mailbox'} · ${time}`;
  if (run.kind === 'statement' && run.rows.length > 1) return `Statements · ${time}`;
  if (run.kind === 'statement') {
    return [run.root.label || 'Statement', live(run) ?? time].join(' · ');
  }
  if (run.kind === 'message') {
    const source = { sms: 'SMS', api: 'API' }[run.root.source ?? ''] ?? 'Message';
    return run.startedAt || !run.root.label ? `${source} · ${time}` : `${source} · ${run.root.label} · ${time}`;
  }
  if (run.kind === 'receipt') return live(run) ?? time;
  return `${STATE_LABELS[rowState({ jobs: [run.root], children: [] })]} · ${time}`;
}

/** The email being worked on now, with its steps filling in. */
function NowProcessing({ row }: { row: JobRow }) {
  return (
    <div className={styles.now}>
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={row.jobs[0].id}
          className={styles.nowInner}
          initial={{ opacity: 0, y: 14 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -10 }}
          transition={{ duration: 0.3, ease: EASE_OUT }}
        >
          <span className={styles.nowTitle}>{rowTitle(row)}</span>
          <StepLine steps={messageSteps(row)} />
        </motion.div>
      </AnimatePresence>
    </div>
  );
}

/** "Queuing emails · 12 of 40". */
function progressText(progress?: JobProgress): string | null {
  if (!progress?.message) return null;
  return progress.total ? `${progress.message} · ${progress.current ?? 0} of ${progress.total}` : progress.message;
}

function Progress({ run, current }: { run: JobRun; current: JobRow | null }) {
  const total = run.emailCount;
  const reading = run.root.progress;
  // While the mailbox job is still working there's no email count, only its own.
  const measured = run.reading && !!reading?.total;
  const percent = measured
    ? Math.round(((reading?.current ?? 0) / (reading?.total ?? 1)) * 100)
    : total > 0
      ? Math.round((run.finished / total) * 100)
      : 0;
  const liveStep = current ? rowJobs(current).find((job) => job.status === 'running')?.progress?.message : undefined;
  // The followed row's own step, not whichever job in the run reported last.
  const doing = current ? currentStep(rowJobs(current)) : run.doing;
  return (
    <motion.div
      className={styles.progressWrap}
      initial={{ height: 0, opacity: 0 }}
      animate={{ height: 'auto', opacity: 1 }}
      exit={{ height: 0, opacity: 0 }}
      transition={{ duration: 0.3, ease: EASE_OUT }}
    >
      <div className={styles.progress}>
        <span className={styles.progressText}>
          {run.reading ? (
            <span>{progressText(reading) ?? 'Reading the mailbox'}</span>
          ) : (
            <span>
              <RollingCount value={run.finished} /> of {total} emails
            </span>
          )}
          {!run.reading && (
            <span className={styles.muted}>{liveStep ?? (doing ? `${doing}…` : 'Waiting…')}</span>
          )}
        </span>
        <div
          className={`${styles.bar} ${run.reading && !measured ? styles.barReading : ''}`}
          role="progressbar"
          aria-label="Emails processed"
          aria-valuenow={measured ? reading?.current : run.reading ? undefined : run.finished}
          aria-valuemin={0}
          aria-valuemax={measured ? reading?.total : total}
        >
          <motion.span
            initial={false}
            animate={run.reading && !measured ? undefined : { width: `${percent}%` }}
            transition={{ duration: 0.6, ease: EASE_OUT }}
          />
        </div>
        {current && isMessageRow(current) && <NowProcessing row={current} />}
      </div>
    </motion.div>
  );
}

function RunView({
  run,
  show,
  query,
  forceOpen,
  ...props
}: RowListProps & {
  run: ListedRun;
  show: ShowFilter;
  query: string;
  forceOpen: boolean;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const [followedId, setFollowedId] = useState<string | null>(null);

  const groups = useMemo(() => {
    const byGroup: Record<EmailGroup, JobRow[]> = {
      attention: [],
      active: [],
      created: [],
      skipped: [],
      cancelled: [],
    };
    for (const row of run.rows) byGroup[emailGroup(row)].push(row);
    return byGroup;
  }, [run.rows]);

  const needle = query.trim().toLowerCase();
  const visible = (group: EmailGroup): JobRow[] => {
    if (show !== 'all' && show !== group) return [];
    if (!needle) return groups[group];
    return groups[group].filter((row) => rowTitle(row).toLowerCase().includes(needle));
  };
  const shownRows = (Object.keys(groups) as EmailGroup[]).flatMap(visible);
  const filtering = show !== 'all' || needle !== '';
  if (filtering && shownRows.length === 0) return null;

  const hasOpenRow = shownRows.some((row) => row.jobs[0].id === props.openRowId);
  // A day's row can hold many emails; opened, it would push the other days off screen.
  const flagged = groups.attention.length > 0 && !run.startedAt;
  const open = userOpen ?? (run.active || flagged || forceOpen || filtering || hasOpenRow);
  // Several rows run at once, and each reports on its own. Stay on one row
  // until it finishes, or the steps on show would jump between them.
  const current =
    groups.active.find((row) => row.jobs[0].id === followedId) ??
    groups.active.find((row) => rowJobs(row).some((job) => job.status === 'running')) ??
    groups.active[0] ??
    null;
  const currentId = current?.jobs[0].id ?? null;
  if (currentId !== followedId) setFollowedId(currentId);

  const shownSections = SECTIONS.filter(({ group }) => visible(group).length > 0);
  const isMain = ({ openByDefault }: (typeof SECTIONS)[number]) => openByDefault;
  const main = shownSections.filter(isMain);
  const side = shownSections.filter((section) => !isMain(section));
  const split = main.length > 0 && side.length > 0;
  const renderSection = ({ group, title, icon, openByDefault }: (typeof SECTIONS)[number]) => (
    <Section
      key={group}
      group={group}
      title={
        run.kind !== 'statement'
          ? title
          : group === 'created'
            ? 'Statements read'
            : group === 'skipped'
              ? 'No transactions found'
              : title
      }
      icon={icon}
      rows={visible(group)}
      defaultOpen={openByDefault || filtering}
      {...props}
    />
  );

  return (
    <section className={`${styles.run} ${run.active ? styles.runActive : ''}`}>
      <button type="button" className={styles.runHeader} aria-expanded={open} onClick={() => setUserOpen(!open)}>
        <span className={styles.runIcon}>
          {run.active ? (
            <CircleNotch size={20} className={styles.spin} />
          ) : groups.attention.length > 0 ? (
            <Warning size={20} className={styles.warn} />
          ) : run.kind === 'statement' || run.kind === 'receipt' ? (
            <FileText size={20} className={styles.muted} />
          ) : run.kind === 'other' ? (
            <CheckCircle size={20} className={styles.muted} />
          ) : (
            <EnvelopeSimple size={20} className={styles.muted} />
          )}
        </span>
        <span className={styles.runText}>
          <span className={styles.runTitle}>{runTitle(run, groups.attention.length, groups.created.length)}</span>
          <span className={styles.runMeta}>{runMeta(run)}</span>
        </span>
        <CaretRight size={16} className={`${styles.caret} ${open ? styles.caretOpen : ''}`} />
      </button>

      <AnimatePresence initial={false}>
        {run.active && run.kind === 'mailbox' && <Progress key="progress" run={run} current={current} />}
      </AnimatePresence>

      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            className={styles.runBodyWrap}
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.25, ease: EASE_OUT }}
          >
            {(run.kind === 'statement' || run.kind === 'receipt') && run.rows.length === 1 ? (
              // One statement or bill, so its details sit right under the header.
              <div className={styles.runBody}>
                {groups.attention.length > 0 && <RowActions row={run.rows[0]} />}
                <RowDetails row={run.rows[0]} />
              </div>
            ) : (
              <div className={`${styles.runBody} ${split ? styles.runBodySplit : ''}`}>
                {main.length > 0 && <div className={styles.runColumn}>{main.map(renderSection)}</div>}
                {side.length > 0 && <div className={styles.runColumn}>{side.map(renderSection)}</div>}
              </div>
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  );
}

function isEmptySync(run: JobRun): boolean {
  return run.kind === 'mailbox' && run.rows.length === 0 && !run.active;
}

export default function Jobs() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const [retryingCode, setRetryingCode] = useState<string | null>(null);
  const dispatch = useAppDispatch();
  const { setHeaderContent } = useHeader();
  const { list, listLoading, error, filters, updatedAt } = useAppSelector((state) => state.jobs);
  const [openRowId, setOpenRowId] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [show, setShow] = useState<ShowFilter>('all');
  const [source, setSource] = useState<SourceFilter>('all');
  const [refreshes, setRefreshes] = useState(0);
  const [daysShown, setDaysShown] = useState(DAYS_PER_STEP);
  const [searchParams, setSearchParams] = useSearchParams();
  const viewParam = searchParams.get('view');
  const view =
    viewParam === 'review' || viewParam === 'pipeline' || viewParam === 'schedules' ? viewParam : 'activity';
  const changeView = (next: typeof view) =>
    setSearchParams(
      (params) => {
        if (next === 'activity') params.delete('view');
        else params.set('view', next);
        return params;
      },
      { replace: true },
    );

  useEffect(() => {
    setHeaderContent(null);
  }, [setHeaderContent]);

  useEffect(() => {
    dispatch(fetchJobs());
  }, [dispatch, filters]);

  // A busy import sends many updates a second, so they share one reload.
  const liveVersion = useAppSelector((state) => state.jobs.liveVersion);
  const reloadTimer = useRef<number | null>(null);
  useEffect(() => {
    if (liveVersion === 0 || reloadTimer.current !== null) return;
    reloadTimer.current = window.setTimeout(() => {
      reloadTimer.current = null;
      dispatch(fetchJobs());
    }, LIVE_RELOAD_MS);
  }, [dispatch, liveVersion]);
  useEffect(
    () => () => {
      if (reloadTimer.current !== null) window.clearTimeout(reloadTimer.current);
      reloadTimer.current = null;
    },
    [],
  );

  useEffect(
    () => () => {
      dispatch(jobDetailsCleared());
      // The filters live in the store, so they'd still hide jobs on the next visit.
      dispatch(jobFiltersChanged({ errorCode: '', jobId: '' }));
    },
    [dispatch],
  );

  // A failure that's been fixed loses its chip, and with it the only way to
  // turn its filter off.
  useEffect(() => {
    if (list && filters.errorCode && !list.failures.some((failure) => failure.code === filters.errorCode)) {
      dispatch(jobFiltersChanged({ errorCode: '' }));
    }
  }, [dispatch, list, filters.errorCode]);

  const counts = list?.counts;
  const isActive = !!counts && counts.running + counts.queued + counts.retrying > 0;
  const refreshing = listLoading === LoadingState.PENDING;

  const allRuns = useMemo(() => (list?.trees ?? []).flatMap((tree) => buildRun(tree) ?? []), [list?.trees]);
  const filtering = show !== 'all' || search.trim() !== '' || filters.errorCode !== '';
  // Filters look for particular items, so matches stay under their own run.
  const runs = useMemo(() => {
    const shown = allRuns.filter((run) => !isEmptySync(run) && (source === 'all' || runSource(run) === source));
    return filtering ? shown : mergeBySource(shown);
  }, [allRuns, filtering, source]);

  // ?job=<id> (from a notification) finds that job's message and opens it.
  const linkedJobId = searchParams.get('job');
  useEffect(() => {
    if (!linkedJobId || !UUID_PATTERN.test(linkedJobId)) return;
    setSearch(linkedJobId);
    dispatch(jobFiltersChanged({ jobId: linkedJobId }));
  }, [dispatch, linkedJobId]);
  useEffect(() => {
    if (!linkedJobId) return;
    const row = allRuns.flatMap((run) => run.rows).find((r) => rowJobs(r).some((job) => job.id === linkedJobId));
    if (row) setOpenRowId(row.jobs[0].id);
  }, [allRuns, linkedJobId]);

  const changeSearch = (value: string) => {
    setSearch(value);
    const jobId = UUID_PATTERN.test(value.trim()) ? value.trim() : '';
    if (jobId !== filters.jobId) dispatch(jobFiltersChanged({ jobId }));
  };
  const toggleRow = (id: string) => setOpenRowId((current) => (current === id ? null : id));

  const retryAll = async (code: string) => {
    setRetryingCode(code);
    try {
      const retried = await dispatch(retryFailedJobs(code)).unwrap();
      toast.success(retried > 0 ? `${plural(retried, 'job', 'jobs')} queued again` : 'Nothing has failed for good yet');
    } catch (err) {
      toast.error("Couldn't retry those jobs", { description: errorMessage(err, 'Please try again.') });
    } finally {
      setRetryingCode(null);
    }
  };

  const total = list?.total ?? 0;
  const failures = list?.failures ?? [];
  const query = filters.jobId ? '' : search;
  const anyAttention = runs.some((run) => run.rows.some((row) => emailGroup(row) === 'attention'));
  const days = useMemo(() => splitByDay(runs), [runs]);
  const shownDays = filtering ? days : days.slice(0, daysShown);
  const loaded = list?.trees?.length ?? 0;
  // Fewer than asked for means there's nothing further to get.
  const canLoadMore = total > loaded && loaded >= filters.limit && filters.limit < JOBS_MAX_LIMIT;
  // One more day than is on screen proves the last one shown is complete.
  const needsMore = listLoading === LoadingState.SUCCESS && canLoadMore && days.length <= daysShown;
  useEffect(() => {
    if (needsMore) {
      dispatch(jobFiltersChanged({ limit: Math.min(filters.limit + JOBS_PAGE_SIZE, JOBS_MAX_LIMIT) }));
    }
  }, [dispatch, needsMore, filters.limit]);

  return (
    <MotionConfig reducedMotion="user">
      <div className={styles.page}>
        <div className={styles.views} role="tablist" aria-label="Jobs view">
          {(
            [
              ['activity', 'Activity'],
              ['review', 'Review'],
              ['pipeline', 'Pipelines'],
              ['schedules', 'Schedules'],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={view === id}
              className={`${styles.view} ${view === id ? styles.viewOn : ''}`}
              onClick={() => changeView(id)}
            >
              {label}
            </button>
          ))}
        </div>

        {view === 'review' ? (
          <ReviewView />
        ) : view === 'pipeline' ? (
          <PipelineView />
        ) : view === 'schedules' ? (
          <ScheduleView />
        ) : list && !list.enabled ? (
          <div className={styles.empty}>
            The job queue is off. Set <code>JOB_DRIVER=postgres</code> on the API to see jobs here.
          </div>
        ) : (
          <>
            <div className={styles.toolbar}>
              <label className={styles.search}>
                <MagnifyingGlass size={16} />
                <input
                  aria-label="Search by subject, file name or job ID"
                  placeholder="Search subject, file name or job ID"
                  value={search}
                  onChange={(event) => changeSearch(event.target.value)}
                />
              </label>
              <Select
                aria-label="Show only"
                value={source}
                onChange={(event) => setSource(event.target.value as SourceFilter)}
              >
                {SOURCE_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
              <Select aria-label="Status" value={show} onChange={(event) => setShow(event.target.value as ShowFilter)}>
                {SHOW_OPTIONS.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
              <span className={styles.updated}>
                {isActive && <span className={styles.liveDotOn} />}
                {updatedAt && `Updated ${formatClock(updatedAt)}`}
              </span>
              <Button
                variant="secondary"
                disabled={refreshing}
                onClick={() => {
                  setRefreshes((count) => count + 1);
                  dispatch(fetchJobs());
                }}
              >
                <motion.span
                  className={styles.refreshIcon}
                  animate={{ rotate: refreshes * 360 }}
                  transition={{ duration: 0.6, ease: EASE_OUT }}
                >
                  <ArrowsClockwise size={16} />
                </motion.span>
                Refresh
              </Button>
            </div>

            {failures.length > 0 && (
              <div className={styles.failures}>
                <h4 className={styles.groupTitle}>Failing now</h4>
                {failures.map((failure) => (
                  <div key={failure.code} className={styles.failureLine}>
                    <button
                      type="button"
                      className={`${styles.failure} ${filters.errorCode === failure.code ? styles.failureOn : ''}`}
                      aria-pressed={filters.errorCode === failure.code}
                      onClick={() =>
                        dispatch(
                          jobFiltersChanged({
                            errorCode: filters.errorCode === failure.code ? '' : failure.code,
                          }),
                        )
                      }
                    >
                      <span className={styles.failureText} title={`${failure.code}: ${failure.message}`}>
                        {explainError(`${failure.code}: ${failure.message}`).title}
                      </span>
                      <span className={styles.failureMeta}>
                        <span className={styles.muted}>
                          {plural(failure.count, 'job', 'jobs')} · {formatAgo(failure.lastSeen)}
                        </span>
                        {filters.errorCode === failure.code && <X size={14} weight="bold" aria-hidden="true" />}
                      </span>
                    </button>
                    {!isDemoUser && (
                      <Button
                        variant="secondary"
                        disabled={retryingCode !== null}
                        onClick={() => void retryAll(failure.code)}
                      >
                        <ArrowsClockwise
                          size={16}
                          className={retryingCode === failure.code ? styles.spin : undefined}
                        />
                        Retry all
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            )}

            {filters.errorCode && (
              <p className={styles.filterNote}>
                <span>
                  Only showing jobs where: {explainError(filters.errorCode).title} <code>{filters.errorCode}</code>
                </span>
                <Button variant="ghost" size="sm" onClick={() => dispatch(jobFiltersChanged({ errorCode: '' }))}>
                  Show all jobs
                </Button>
              </p>
            )}

            {list && runs.length > 0 && !anyAttention && !isActive && !filtering && source === 'all' && (
              <p className={styles.allClear}>
                <CheckCircle size={18} />
                Nothing needs attention.
              </p>
            )}

            {listLoading === LoadingState.ERROR && <div className={styles.empty}>{error}</div>}
            {!list && listLoading === LoadingState.PENDING && <div className={styles.empty}>Loading jobs…</div>}
            {list && runs.length === 0 && listLoading !== LoadingState.ERROR && (
              <div className={styles.empty}>{filtering || source !== 'all' ? 'Nothing matches.' : 'No jobs yet.'}</div>
            )}

            <div className={styles.days}>
              {shownDays.map((day, index) => (
                <section key={day.key} className={styles.day} aria-label={dayLabel(day.date)}>
                  <h3 className={styles.dayHeading}>
                    {index > 0 && <span className={styles.dayRule} aria-hidden="true" />}
                    <span>{dayLabel(day.date)}</span>
                    {index > 0 && <span className={styles.dayRule} aria-hidden="true" />}
                  </h3>
                  <div className={styles.runs}>
                    {day.runs.map((run) => (
                      <RunView
                        key={run.id}
                        run={run}
                        show={show}
                        query={query}
                        forceOpen={filters.jobId !== '' || filters.errorCode !== ''}
                        openRowId={openRowId}
                        onToggle={toggleRow}
                      />
                    ))}
                  </div>
                </section>
              ))}
            </div>

            {(canLoadMore || (!filtering && days.length > daysShown)) && (
              <div className={styles.pager}>
                <Button
                  variant="secondary"
                  disabled={refreshing}
                  onClick={() => setDaysShown((count) => (filtering ? days.length : count) + DAYS_PER_STEP)}
                >
                  Show older
                </Button>
              </div>
            )}
          </>
        )}
      </div>
    </MotionConfig>
  );
}
