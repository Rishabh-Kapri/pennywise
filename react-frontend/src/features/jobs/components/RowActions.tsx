import { canContinueReview } from '../reviewForm';
import type { MessageReview } from '../types/job.types';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { ArrowRight, ArrowsClockwise } from '@phosphor-icons/react';
import { useNavigate } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { attempt, toast } from '@/utils';
import { canRunAgain, isMailboxJob, isParked, isReceiptRow, isStatementRow, isStopped, rowJobs, type JobRow } from '../jobTree';
import { messagePrefill } from '../messagePrefill';
import { fetchJobDetail, runJobAction } from '../store/jobSlice';
import parts from './JobParts.module.css';
import styles from './RowActions.module.css';

/** Actions for rows needing attention, and for finished messages opened in the details. */
export function RowActions({ row, review }: { row: JobRow; review?: MessageReview }) {
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const actingJobId = useAppSelector((state) => state.jobs.actingJobId);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const [preparing, setPreparing] = useState(false);

  const first = row.jobs[0];
  const dead = rowJobs(row).find((job) => job.status === 'dead');
  const needsAttention = !!dead || isStopped(row);
  const rerunnable = canRunAgain(row);
  const parked = isParked(row);
  if (!canEdit || (!needsAttention && !rerunnable)) return null;

  const isMessage = first.type === 'message.received';
  const busy = preparing || actingJobId !== null;

  const act = (id: string, action: 'retry' | 'run-again' | 'continue' | 'dismiss', done: string, failed: string) =>
    attempt(failed, async () => {
      await dispatch(runJobAction({ id, action })).unwrap();
      toast.success(done);
    }, 'Please try again.');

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
    const opened = await attempt("Couldn't read this email's details", async () => {
      const detail = await dispatch(fetchJobDetail(source.id)).unwrap();
      navigate('/transactions', {
        state: { prefill: messagePrefill(detail, accounts, payees, review), dismissJobId: first.id },
      });
    }, 'Please try again.');
    if (!opened) setPreparing(false);
  };

  return (
    <div className={styles.rowActions}>
      {dead && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={() => void act(dead.id, 'retry', 'Queued again', "Couldn't retry it")}
        >
          <ArrowsClockwise size={16} className={actingJobId === dead.id ? parts.spin : undefined} />
          Retry
        </Button>
      )}
      {parked && canContinueReview(review) && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={() => void act(first.id, 'continue', 'Carrying on', "Couldn't continue it")}
        >
          <ArrowRight size={16} />
          Continue
        </Button>
      )}
      {rerunnable && (
        <Button
          variant={needsAttention ? 'primary' : 'secondary'}
          disabled={busy}
          onClick={() => void act(first.id, 'run-again', 'Running it again', "Couldn't run it again")}
        >
          <ArrowsClockwise size={16} className={actingJobId === first.id ? parts.spin : undefined} />
          Run again
        </Button>
      )}
      {needsAttention && isMessage && (
        <Button variant="secondary" disabled={busy} onClick={() => void createByHand()}>
          {parked ? 'Edit and create' : 'Create by hand'}
        </Button>
      )}
      {needsAttention && !isMailboxJob(first.type) && (
        <Button variant="ghost" size="sm" disabled={busy} onClick={dismiss}>
          {parked ? 'Not a transaction' : 'Dismiss'}
        </Button>
      )}
    </div>
  );
}
