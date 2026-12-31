import { useEffect, useState } from 'react';
import { ArrowRight, ArrowSquareOut, CaretDown, CaretRight } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, buttonClassName } from '@/components/common';
import { explainError, LoadingState } from '@/utils';
import { jobMessage, jobReview } from '../jobPayload';
import {
  canRunAgain,
  carrierJob,
  focusJob,
  isMessageRow,
  isParked,
  isStatementRow,
  isStopped,
  jobLabel,
  jobState,
  rowJobs,
  isReceiptRow,
  rowReceipt,
  shortSteps,
  waitingForServer,
  type JobRow,
} from '../jobTree';
import { rowReason } from '../rowText';
import { fetchJobDetail } from '../store/jobSlice';
import { JobTechnical } from './JobTechnical';
import { MessageTrail } from './MessageTrail';
import { RowActions } from './RowActions';
import { StepTabs } from './StepTabs';
import { UsageReceipt } from './UsageReceipt';
import parts from './JobParts.module.css';
import trail from './MessageTrail.module.css';
import styles from './RowDetails.module.css';

/** What opening a row shows. It loads the jobs it needs, again after each refresh. */
export function RowDetails({ row }: { row: JobRow }) {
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
  // In words here; the error as the server wrote it is in technical details.
  // A job that recovered keeps its last error; that's history, so it's there too.
  const problem = ['failed', 'retrying'].includes(jobState(focus)) && !waitingForServer(focus) && focus.lastError ? explainError(focus.lastError) : null;
  const shown = details[shownId];
  const isMessage = isMessageRow(row);
  const { reason } = jobMessage(summary);
  const carrierId = isMessage ? carrierJob(row)?.id : undefined;
  const parked = isParked(row);
  const review = parked ? jobReview(summary) : undefined;
  const receipt = rowReceipt(row);
  const createdIds = receipt?.transactionId
    ? [receipt.transactionId]
    : jobs.flatMap((job) => (job.type === 'transaction.create' ? (job.transactionIds ?? []) : []));

  useEffect(() => {
    dispatch(fetchJobDetail(focus.id));
    if (carrierId && carrierId !== focus.id) dispatch(fetchJobDetail(carrierId));
    if (shownId !== focus.id && shownId !== carrierId) dispatch(fetchJobDetail(shownId));
  }, [dispatch, focus.id, carrierId, shownId, updatedAt]);

  const links = (createdIds.length > 0 || receipt?.status === 'waiting') && (
    <div className={styles.openLinks}>
      {createdIds.map((id, i) => (
        <Link key={id} to={`/transactions/${id}`} className={buttonClassName({ size: 'sm' })}>
          <ArrowSquareOut size={16} />
          {createdIds.length > 1 ? `Open transaction ${i + 1}` : 'Open transaction'}
        </Link>
      ))}
      {receipt?.status === 'waiting' && (
        <Link to="/transactions" className={buttonClassName({ size: 'sm' })}>
          <ArrowRight size={16} />
          Finish it
        </Link>
      )}
    </div>
  );
  const what = (
    <>
      <p>{rowReason(row, reason)}</p>
      {problem && (
        <p className={parts.errorText}>
          {problem.title}
          {problem.detail && <span className={styles.errorWhy}>{problem.detail}</span>}
        </p>
      )}
    </>
  );
  // Rows that need attention have their actions beside them, except in Review.
  const actions = parked ? summary && <RowActions row={row} review={review} /> : canRunAgain(row) && !isStopped(row) && <RowActions row={row} />;

  return (
    <div className={styles.rowDetails}>
      {isMessage ? (
        <MessageTrail row={row} reason={what} review={review}>
          {links}
          {actions}
        </MessageTrail>
      ) : (
        <div className={trail.panel}>
          {(isStatementRow(row) || (isReceiptRow(row) && receipt?.status !== 'attached')) && (
            <StepTabs steps={shortSteps(row)} label="How it was handled" />
          )}
          <div className={trail.body}>
            <div>{what}</div>
            {links}
          </div>
        </div>
      )}
      <UsageReceipt jobs={jobs} />
      {!summary && detailLoading === LoadingState.ERROR && (
        <p className={parts.muted}>Couldn't load the details of this job.</p>
      )}

      <div className={parts.actions}>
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
          {shown ? <JobTechnical detail={shown} /> : <p className={parts.muted}>Loading…</p>}
        </div>
      )}
    </div>
  );
}
