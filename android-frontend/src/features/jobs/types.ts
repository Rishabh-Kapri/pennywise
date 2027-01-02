import type { JobMessage, SentRequest } from './sentRequest';
import type { AIModelKind, AIProviderName } from '../ai/llmSetup';

export type JobStatus = 'queued' | 'running' | 'succeeded' | 'cancelled' | 'dead';

export interface ModelUsage {
  calls: number;
  /** How many of the calls got no answer. */
  failed?: number;
  /** The last model that answered. */
  model?: string;
  /** Some call went to a model that isn't on the user's own server. */
  cloud?: boolean;
}

/** What a job says it is doing while it runs. */
export interface JobProgress {
  message?: string;
  current?: number;
  total?: number;
}

export interface JobReceipt {
  status: 'reading' | 'waiting' | 'added' | 'matched' | 'deleted' | 'removed' | 'private' | 'attached';
  /** How many items were read. */
  items?: number;
  /** Why it waits for a person. */
  problem?: string;
  transactionId?: string;
  /** The payment an attached receipt is on. */
  payment?: { payee: string; amount: number };
}

export interface JobSummary {
  id: string;
  parentId?: string;
  type: string;
  queue: string;
  status: JobStatus;
  attempt: number;
  maxAttempts: number;
  /** The subject, mailbox address, or how a message ended. */
  label?: string;
  /** Where a message.received job came from: email, sms or api. */
  source?: string;
  /** Rows a finished statement.extract read; 0 = no transactions found. */
  statementRows?: number;
  /** How many old jobs a finished jobs.prune cleared. */
  clearedJobs?: number;
  /** What a finished transaction.create made (or found already there). */
  transactionIds?: string[];
  progress?: JobProgress;
  /** What became of the bill or receipt a receipt.* job is about. */
  receipt?: JobReceipt;
  /** It's about something this person can't open, so its details are left out. */
  private?: boolean;
  /** What the step's model calls used so far. Absent for steps that call none. */
  usage?: ModelUsage;
  lastError?: string;
  runAt: string;
  startedAt?: string;
  completedAt?: string;
  createdAt: string;
}

export interface JobTree {
  rootId: string;
  /** Every job under the root and the root itself, oldest first. */
  jobs: JobSummary[];
}

export interface JobFailure {
  code: string;
  message: string;
  count: number;
  lastSeen: string;
}

export interface JobList {
  /** False when the API has no job store. */
  enabled: boolean;
  failures: JobFailure[];
  trees: JobTree[];
  total: number;
}

export interface JobEvent {
  type: 'enqueued' | 'claimed' | 'retry_scheduled' | 'reaped' | 'completed' | 'dead' | 'cancelled' | 'manual_retry';
  status: JobStatus;
  attempt: number;
  actor: string;
  error?: string;
  reason?: string;
  durationMs?: number;
  nextRunAt?: string;
  createdAt: string;
}

export interface JobDetail extends JobSummary {
  payload?: unknown;
  result?: unknown;
  /** The bank message the job is about. */
  message?: JobMessage;
  /** What the step sent to models, after the privacy filter. */
  sent?: SentRequest[];
  events: JobEvent[];
}

/** Why a message waits for a person. Reviews parked before reasons existed have none. */
export type MessageReviewReason =
  | 'unsure'
  | 'unverified'
  | 'no_category'
  | 'predict_off'
  | 'step_failed'
  | 'possible_duplicate'
  | 'unknown_account'
  | 'closed_account'
  | 'foreign_currency'
  | 'unverified_sender';

/** The payee and category a step chose, or suggested without a category it could match. */
export interface MessagePrediction {
  payeeName: string;
  categoryName: string;
  confidence: number;
  source: string;
  reasoning?: string;
  model?: string;
}

/** The transaction a parked message would make. Only the parts Review reads. */
export interface MessageDraft {
  source?: { currency?: string };
  message?: { source?: string; sender?: string; subject?: string; receivedAt?: string };
  verdict?: { type?: string };
  entities?: { account?: string; merchant?: string; amount?: number; date?: string; currency?: string };
  prediction?: MessagePrediction;
}

/** What a person needs to decide about a message parked for review. */
export interface MessageReview {
  step: string;
  reason?: MessageReviewReason;
  /** The message as a person reads it, as plain text. */
  text: string;
  entities?: {
    account?: string;
    merchant?: string;
    amount?: number;
    date?: string;
    currency?: string;
    channel?: string;
    vpa?: string;
    ref?: string;
  };
  /** Which of amount, account, date and merchant to double-check. */
  unsure?: string[];
  /** Set when the message has what a transaction needs, so it can continue. */
  resume?: { payload?: MessageDraft };
  /** The model's answer when it wasn't enough to go on. */
  suggestion?: MessagePrediction;
  /** The transaction it would make, for Review to finish. Absent before the details were read. */
  draft?: MessageDraft;
  /** The transaction it may repeat. */
  duplicateOf?: string;
  /** What failed, when a step ran out of attempts. */
  error?: string;
}

/** POST /messages/:id/create body: a person's own payee, category and account. */
export interface ReviewChoice {
  /** Only set after the reviewer enters the converted amount. */
  currency?: 'INR';
  payeeName: string;
  categoryId: string;
  accountId: string;
  /** Positive. */
  amount: number;
  /** debit = money out, credit = money in. */
  direction: 'debit' | 'credit';
  /** YYYY-MM-DD */
  date: string;
}

/** The steps a message can be sent through again from. */
export type RerunStep = 'check' | 'extract' | 'predict';

/** POST /messages/rerun body. adapter and modelId apply to this run only. */
export interface RerunInput {
  messageIds: string[];
  from: RerunStep;
  adapter?: string;
  modelId?: string;
}

export interface RerunResult {
  queued: number;
  skipped: { messageId: string; reason: string }[];
}

/** Where one bank message stands (GET /messages). */
export interface InboundMessage {
  id: string;
  source: string;
  status: string;
  outcome: string;
  reason?: string;
  review?: MessageReview;
  transactionIds: string[];
  /** The pipeline.report job that ended its run; opens it in Jobs. */
  reportJobId: string;
  reportedAt: string;
}

export interface InboundMessageList {
  status: string;
  items: InboundMessage[];
  /** Messages per status, beyond the page of items. */
  counts: Record<string, number>;
}

/** The result a message pipeline step stores. */
export interface MessageStepResult {
  output?: unknown;
  nextJobType?: string;
  outcome?: string;
}

export interface PipelineAdapter {
  id: string;
  label: string;
  description: string;
  usesModel?: boolean;
  modelKind?: AIModelKind;
  unavailable?: boolean;
}

export interface PipelineModelRef {
  id: string;
  kind: AIModelKind;
  provider: AIProviderName;
  slug: string;
}

export interface PipelineStepChoice {
  adapter: string;
  model?: PipelineModelRef;
  fallback: boolean;
}

export interface PipelineStep {
  id: string;
  label: string;
  description: string;
  adapters: PipelineAdapter[];
  defaultAdapter: string;
  fallback?: boolean;
  override: { adapter: string | null; modelId: string | null; fallback: boolean | null; updatedAt: string } | null;
  effective: PipelineStepChoice;
  warning?: string;
}

export interface Pipeline {
  id: string;
  label: string;
  description: string;
  version: number;
  steps: PipelineStep[];
}

export interface PipelineCatalog {
  defaults: Partial<Record<AIModelKind, PipelineModelRef>>;
  pipelines: Pipeline[];
}

/** Mirrors react-frontend jobs/types/schedule.types.ts. */
export interface JobScheduleRun {
  jobId: string;
  status: JobStatus;
  scheduledFor: string;
  completedAt?: string;
  lastError?: string;
}

export interface JobSchedule {
  id: string;
  type: string;
  /** What it's for, such as the mailbox address. */
  label?: string;
  cron: string;
  timezone: string;
  enabled: boolean;
  nextRunAt: string;
  lastRun?: JobScheduleRun;
}

/** Clearing old jobs: off until the budget's owner turns it on. */
export interface JobCleanupSettings {
  enabled: boolean;
  keepDays: number;
  every: '12h' | 'day' | 'week';
}

export interface JobCleanup extends JobCleanupSettings {
  canEdit: boolean;
  nextRunAt?: string;
  lastRun?: JobScheduleRun;
}

export interface JobScheduleList {
  /** False when the server has no job store. */
  enabled: boolean;
  schedules: JobSchedule[];
  /** Missing on an older server. */
  cleanup?: JobCleanup;
}
