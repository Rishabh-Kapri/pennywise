import { useState, type ReactNode } from 'react';
import { useAppSelector } from '@/app/hooks';
import { LoadingState } from '@/utils';
import { jobMessage } from '../jobPayload';
import { formatTime } from '../jobTime';
import { carrierJob, messageSteps, rowOutcome, rowState, type JobRow } from '../jobTree';
import { readFrom, STEP_NOTES, stepType } from '../messageRead';
import { outcomeNote } from '../rowText';
import type { MessageReview } from '../types/job.types';
import { MessageFacts } from './MessageFacts';
import { StepTabs } from './StepTabs';
import parts from './JobParts.module.css';
import styles from './MessageTrail.module.css';

/** How a message became a transaction, or didn't: each step, and what was known by then. */
export function MessageTrail({
  row,
  reason,
  review,
  children,
}: {
  row: JobRow;
  /** Why it ended where it did, shown on its last step. */
  reason: ReactNode;
  review?: MessageReview;
  /** What can be done about it, under the details. */
  children?: ReactNode;
}) {
  const steps = messageSteps(row);
  const reached = steps.reduce((last, step, i) => (step.job && step.state !== 'queued' ? i : last), 0);
  const [picked, setPicked] = useState<number>();
  const selected = picked ?? reached;
  // Learning comes after the transaction is in.
  const settled = steps[reached].job?.type === 'transaction.learn' ? reached - 1 : reached;
  const carrier = carrierJob(row);
  const detail = useAppSelector((state) => (carrier ? state.jobs.details[carrier.id] : undefined));

  const failed = useAppSelector((state) => state.jobs.detailLoading === LoadingState.ERROR);
  const { sender, receivedAt } = jobMessage(detail);
  const over = !['running', 'queued', 'retrying'].includes(rowState(row));
  const step = steps[selected];
  const at = stepType(step);
  const outcome = rowOutcome(row);
  const note = selected === reached ? reason : step.state === 'skipped' ? `Skipped: ${SKIPPED[at] ?? 'it wasn’t needed.'}` : STEP_NOTES[at];
  const text = detail?.message?.text ?? review?.text;
  const added = outcome === 'transaction_created' && selected >= settled;

  return (
    <div className={styles.panel}>
      <StepTabs steps={steps} selected={selected} onSelect={setPicked} label="How this message was handled" />
      <div className={styles.note} aria-live="polite">
        {note}
      </div>
      <div className={styles.body}>
        {detail || review ? (
          <MessageFacts
            title={detail?.message?.sender ?? sender}
            when={receivedAt && formatTime(receivedAt)}
            text={text}
            read={readFrom(detail, review)}
            unsure={review?.unsure}
            at={at}
            last={over ? stepType(steps[reached]) : undefined}
          >
            <p className={styles.result} data-added={added || undefined}>
              {selected < settled || !over ? 'Not added yet' : outcomeNote(outcome)}
            </p>
          </MessageFacts>
        ) : (
          <p className={parts.muted}>{failed ? 'Couldn’t load this message.' : 'Loading the message…'}</p>
        )}
        {children && <div className={styles.actions}>{children}</div>}
      </div>
    </div>
  );
}

/** Why a step had nothing to do. */
const SKIPPED: Record<string, string> = {
  'message.verify': 'checking the details is turned off.',
  'message.lookup': 'looking in past payments is turned off.',
  'message.predict': 'the category was already known.',
};
