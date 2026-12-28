import type { JobRun } from './jobTree';

export type ShowFilter = 'all' | 'attention' | 'active' | 'created' | 'skipped';

export const SHOW_OPTIONS: { value: ShowFilter; label: string }[] = [
  { value: 'all', label: 'Any status' },
  { value: 'attention', label: 'Needs attention' },
  { value: 'active', label: 'In progress' },
  { value: 'created', label: 'Completed' },
  { value: 'skipped', label: 'No new transaction' },
];

/** What a run came from, for the "show only" filter. */
export type SourceFilter = 'all' | 'email' | 'message' | 'statement';

export const SOURCE_OPTIONS: { value: SourceFilter; label: string }[] = [
  { value: 'all', label: 'Everything' },
  { value: 'email', label: 'Emails' },
  { value: 'message', label: 'SMS and API' },
  { value: 'statement', label: 'Statements' },
];

/** Jobs that are neither a message nor a statement only show under Everything. */
export function runSource(run: JobRun): SourceFilter | null {
  if (run.kind === 'mailbox') return 'email';
  if (run.kind === 'statement') return 'statement';
  if (run.kind === 'message') return ['sms', 'api'].includes(run.root.source ?? '') ? 'message' : 'email';
  return null;
}

export function isEmptySync(run: JobRun): boolean {
  return run.kind === 'mailbox' && run.rows.length === 0 && !run.active;
}
