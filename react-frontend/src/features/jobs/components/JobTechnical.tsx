import { useCanEdit } from '@/features/sharing/useCanEdit';
import { Fragment, useMemo, useState } from 'react';
import { CaretDown, CaretRight, Copy, Prohibit } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { attempt, toast } from '@/utils';
import { formatClock, formatDuration } from '../jobTime';
import { buildAttempts, jobLabel } from '../jobTree';
import { progressText } from '../rowText';
import { runJobAction } from '../store/jobSlice';
import type { JobDetail, MessageStepResult } from '../types/job.types';
import { MessageSent } from './MessageSent';
import parts from './JobParts.module.css';
import styles from './JobTechnical.module.css';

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

export function JobTechnical({ detail }: { detail: JobDetail }) {
  const dispatch = useAppDispatch();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const busy = useAppSelector((state) => state.jobs.actingJobId === detail.id);
  const attempts = useMemo(() => buildAttempts(detail.events), [detail.events]);
  const stepResult = detail.result as MessageStepResult | null | undefined;

  const facts: [name: string, value: string | null | undefined][] = [
    ['Progress', progressText(detail.progress)],
    ['Next step', stepResult?.nextJobType && jobLabel(stepResult.nextJobType)],
    ['Worker', detail.lockedBy],
    ['Started by', detail.originService],
    ['Correlation ID', detail.correlationId],
  ];

  const cancel = () =>
    attempt("Couldn't cancel job", async () => {
      await dispatch(runJobAction({ id: detail.id, action: 'cancel' })).unwrap();
      toast.success('Job cancelled');
    }, 'Please try again.');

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
          <span className={parts.muted}>
            {detail.private
              ? "It's about something private, so its details aren't shown."
              : detail.status === 'queued' && detail.attempt === 0
                ? 'Not started yet.'
                : 'No history was kept.'}
          </span>
        )}
        {attempts.map((attempt, index) => (
          <div key={attempt.startedAt}>
            <span className={styles.attemptLine}>
              Attempt {index + 1}
              <span className={parts.muted}>
                {formatClock(attempt.startedAt)}
                {attempt.durationMs !== null && ` · ${formatDuration(attempt.durationMs)}`}
              </span>
              {attempt.end && attempt.end.type !== 'completed' && <span className={parts.bad}>Failed</span>}
            </span>
            {attempt.end?.error && <p className={parts.errorText}>{attempt.end.error}</p>}
          </div>
        ))}
      </div>

      <MessageSent detail={detail} />

      <JsonSection title="Input" value={detail.payload} />
      <JsonSection title="Output" value={stepResult?.output ?? detail.result} />

      <dl className={styles.facts}>
        <dt>Job</dt>
        <dd>
          {detail.type} on {detail.queue}
        </dd>
        {facts.map(
          ([name, value]) =>
            value && (
              <Fragment key={name}>
                <dt>{name}</dt>
                <dd>{value}</dd>
              </Fragment>
            ),
        )}
      </dl>

      <div className={parts.actions}>
        {canEdit && detail.status === 'queued' && (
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
