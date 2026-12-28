import { useEffect, useState } from 'react';
import { ArrowRight, ArrowSquareOut, CaretDown, CaretRight } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, buttonClassName } from '@/components/common';
import { explainError, LoadingState } from '@/utils';
import { jobMessage, jobReview } from '../jobPayload';
import { formatTime } from '../jobTime';
import {
  canRunAgain,
  focusJob,
  isMessageRow,
  isParked,
  isStatementRow,
  isStopped,
  jobLabel,
  jobState,
  messageSteps,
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
import { MessageReviewPanel } from './MessageReviewPanel';
import { RowActions } from './RowActions';
import { StepLine } from './StepLine';
import { UsageReceipt } from './UsageReceipt';
import parts from './JobParts.module.css';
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
  const { sender, receivedAt, reason } = jobMessage(summary);
  const parked = isParked(row);
  const review = parked ? jobReview(summary) : undefined;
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
          {summary && <RowActions row={row} review={review} />}
        </MessageReviewPanel>
      ) : (
        <>
          {isMessage && <StepLine steps={messageSteps(row)} />}
          {(isStatementRow(row) || (isReceiptRow(row) && receipt?.status !== 'attached')) && <StepLine steps={shortSteps(row)} />}

          <div>
            <h4 className={parts.detailHeading}>What happened</h4>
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
            {problem && (
              <p className={parts.errorText}>
                {problem.title}
                {problem.detail && <span className={styles.errorWhy}>{problem.detail}</span>}
              </p>
            )}
          </div>

          {sender && (
            <p className={parts.muted}>
              From {sender}
              {receivedAt && ` · Received ${formatTime(receivedAt)}`}
            </p>
          )}
          {/* Stopped messages already have their actions beside the row. */}
          {canRunAgain(row) && !isStopped(row) && <RowActions row={row} />}
        </>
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
          {shown ? <JobTechnical detail={shown} /> : <p className={parts.muted}>Loading…</p>}
        </div>
      )}
    </div>
  );
}
