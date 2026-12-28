import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { ArrowsClockwise, X } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { attempt, explainError, toast } from '@/utils';
import { formatAgo } from '../jobTime';
import { plural } from '../rowText';
import { jobFiltersChanged, retryFailedJobs } from '../store/jobSlice';
import parts from './JobParts.module.css';
import styles from './FailingNow.module.css';

/** The errors stopping jobs now. Picking one shows only its jobs. */
export function FailingNow() {
  const dispatch = useAppDispatch();
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const failures = useAppSelector((state) => state.jobs.list?.failures) ?? [];
  const shownCode = useAppSelector((state) => state.jobs.filters.errorCode);
  const [retryingCode, setRetryingCode] = useState<string | null>(null);

  const showOnly = (errorCode: string) => dispatch(jobFiltersChanged({ errorCode }));

  const retryAll = async (code: string) => {
    setRetryingCode(code);
    await attempt("Couldn't retry those jobs", async () => {
      const retried = await dispatch(retryFailedJobs(code)).unwrap();
      toast.success(retried > 0 ? `${plural(retried, 'job', 'jobs')} queued again` : 'Nothing has failed for good yet');
    }, 'Please try again.');
    setRetryingCode(null);
  };

  return (
    <>
      {failures.length > 0 && (
        <div className={styles.failures}>
          <h4>Failing now</h4>
          {failures.map(({ code, message, count, lastSeen }) => {
            const isShown = shownCode === code;
            const error = `${code}: ${message}`;
            return (
              <div key={code} className={styles.failureLine}>
                <button
                  type="button"
                  className={`${styles.failure} ${isShown ? styles.failureOn : ''}`}
                  aria-pressed={isShown}
                  onClick={() => showOnly(isShown ? '' : code)}
                >
                  <span className={styles.failureText} title={error}>
                    {explainError(error).title}
                  </span>
                  <span className={styles.failureMeta}>
                    <span className={parts.muted}>
                      {plural(count, 'job', 'jobs')} · {formatAgo(lastSeen)}
                    </span>
                    {isShown && <X size={14} weight="bold" aria-hidden="true" />}
                  </span>
                </button>
                {canEdit && (
                  <Button variant="secondary" disabled={retryingCode !== null} onClick={() => void retryAll(code)}>
                    <ArrowsClockwise size={16} className={retryingCode === code ? parts.spin : undefined} />
                    Retry all
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}

      {shownCode && (
        <p className={styles.filterNote}>
          <span>
            Only showing jobs where: {explainError(shownCode).title} <code>{shownCode}</code>
          </span>
          <Button variant="ghost" size="sm" onClick={() => showOnly('')}>
            Show all jobs
          </Button>
        </p>
      )}
    </>
  );
}
