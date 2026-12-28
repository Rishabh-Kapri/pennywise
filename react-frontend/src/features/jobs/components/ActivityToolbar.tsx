import { useState } from 'react';
import { ArrowsClockwise, MagnifyingGlass } from '@phosphor-icons/react';
import { motion } from 'framer-motion';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, Options, Select } from '@/components/common';
import { LoadingState } from '@/utils';
import { SHOW_OPTIONS, SOURCE_OPTIONS, type ShowFilter, type SourceFilter } from '../activityFilters';
import type { JobActivityState } from '../hooks/useJobActivity';
import { formatClock } from '../jobTime';
import { fetchJobs } from '../store/jobSlice';
import { EASE_OUT } from './motion';
import styles from './ActivityToolbar.module.css';

interface ActivityToolbarProps {
  activity: JobActivityState;
  /** Jobs are running or waiting to. */
  isActive: boolean;
}

export function ActivityToolbar({ activity, isActive }: ActivityToolbarProps) {
  const dispatch = useAppDispatch();
  const { listLoading, updatedAt } = useAppSelector((state) => state.jobs);
  const [refreshes, setRefreshes] = useState(0);

  const refresh = () => {
    setRefreshes((count) => count + 1);
    dispatch(fetchJobs());
  };

  return (
    <div className={styles.toolbar}>
      <label className={styles.search}>
        <MagnifyingGlass size={16} />
        <input
          aria-label="Search by subject, file name or job ID"
          placeholder="Search subject, file name or job ID"
          value={activity.search}
          onChange={(event) => activity.changeSearch(event.target.value)}
        />
      </label>
      <Select
        aria-label="Show only"
        value={activity.source}
        onChange={(event) => activity.setSource(event.target.value as SourceFilter)}
      >
        <Options items={SOURCE_OPTIONS} />
      </Select>
      <Select
        aria-label="Status"
        value={activity.show}
        onChange={(event) => activity.setShow(event.target.value as ShowFilter)}
      >
        <Options items={SHOW_OPTIONS} />
      </Select>
      <span className={styles.updated}>
        {isActive && <span className={styles.liveDotOn} />}
        {updatedAt && `Updated ${formatClock(updatedAt)}`}
      </span>
      <Button variant="secondary" disabled={listLoading === LoadingState.PENDING} onClick={refresh}>
        <motion.span
          className={styles.refreshIcon}
          animate={{ rotate: refreshes * 360 }}
          transition={{ duration: 0.6, ease: EASE_OUT }}
        >
          <ArrowsClockwise size={16} />
        </motion.span>
        Refresh
      </Button>
    </div>
  );
}
