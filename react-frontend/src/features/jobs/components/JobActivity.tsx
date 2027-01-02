import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { CheckCircle, MagnifyingGlass, TreeStructure } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Skeleton } from '@/components/common';
import { LoadingState } from '@/utils';
import type { JobActivityState } from '../hooks/useJobActivity';
import { dayLabel } from '../jobTime';
import { emailGroup } from '../jobTree';
import { ActivityToolbar } from './ActivityToolbar';
import { FailingNow } from './FailingNow';
import { RunView } from './RunView';
import parts from './JobParts.module.css';
import styles from './JobActivity.module.css';

/** What the job queue has done, day by day. */
export function JobActivity({ activity }: { activity: JobActivityState }) {
  const { list, listLoading, error, filters } = useAppSelector((state) => state.jobs);
  const { runs, days, filtering, source, openRowId } = activity;

  if (list && !list.enabled) {
    return (
      <div className={parts.empty}>
        The job queue is off. Set <code>JOB_DRIVER=postgres</code> on the API to see jobs here.
      </div>
    );
  }

  const counts = list?.counts;
  const isActive = !!counts && counts.running + counts.queued + counts.retrying > 0;
  const anyAttention = runs.some((run) => run.rows.some((row) => emailGroup(row) === 'attention'));
  const isAllClear = runs.length > 0 && !anyAttention && !isActive && !filtering && source === 'all';

  return (
    <>
      <ActivityToolbar activity={activity} isActive={isActive} />
      <FailingNow />

      {list && isAllClear && (
        <p className={styles.allClear}>
          <CheckCircle size={18} />
          Nothing needs attention.
        </p>
      )}

      {listLoading === LoadingState.ERROR && <div className={parts.empty}>{error}</div>}
      {!list && listLoading === LoadingState.PENDING && (
        <div className={styles.runs} role="status" aria-label="Loading jobs">
          {['38%', '30%', '44%', '34%'].map((width) => (
            <div key={width} className={styles.bone}>
              <Skeleton width={width} height={14} />
              <Skeleton width="18%" height={11} />
            </div>
          ))}
        </div>
      )}
      {list && runs.length === 0 && listLoading !== LoadingState.ERROR && (
        filtering || source !== 'all' ? (
          <SettingsEmpty icon={MagnifyingGlass} title="Nothing matches." />
        ) : (
          <SettingsEmpty icon={TreeStructure} title="No jobs yet." />
        )
      )}

      <div className={styles.days}>
        {days.map((day) => (
          <section key={day.key} className={styles.day} aria-label={dayLabel(day.date)}>
            <h3 className={styles.dayHeading}>{dayLabel(day.date)}</h3>
            <div className={styles.runs}>
              {day.runs.map((run) => (
                <RunView
                  key={run.id}
                  run={run}
                  show={activity.show}
                  query={filters.jobId ? '' : activity.search}
                  forceOpen={filters.jobId !== '' || filters.errorCode !== ''}
                  openRowId={openRowId}
                  onToggle={activity.toggleRow}
                />
              ))}
            </div>
          </section>
        ))}
      </div>

      {activity.hasOlder && (
        <div className={styles.pager}>
          <Button variant="secondary" disabled={listLoading === LoadingState.PENDING} onClick={activity.showOlder}>
            Show older
          </Button>
        </div>
      )}
    </>
  );
}
