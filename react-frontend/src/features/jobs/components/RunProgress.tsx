import { AnimatePresence, motion } from 'framer-motion';
import { currentStep, isMessageRow, messageSteps, rowJobs, type JobRow, type JobRun } from '../jobTree';
import { progressText, rowTitle } from '../rowText';
import { EASE_OUT, FOLD } from './motion';
import { RollingCount } from './RollingCount';
import { StepLine } from './StepLine';
import parts from './JobParts.module.css';
import styles from './RunProgress.module.css';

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

/** How far a running mailbox job has got. */
export function RunProgress({ run, current }: { run: JobRun; current: JobRow | null }) {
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
    <motion.div className={styles.progressWrap} {...FOLD} transition={{ duration: 0.3, ease: EASE_OUT }}>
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
            <span className={parts.muted}>{liveStep ?? (doing ? `${doing}…` : 'Waiting…')}</span>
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
