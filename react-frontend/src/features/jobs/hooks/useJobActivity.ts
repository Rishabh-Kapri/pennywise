import { useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { LoadingState } from '@/utils';
import { isEmptySync, runSource, type ShowFilter, type SourceFilter } from '../activityFilters';
import { buildRun, rowJobs } from '../jobTree';
import { mergeBySource, splitByDay } from '../runGroups';
import { fetchJobs, jobDetailsCleared, jobFiltersChanged, JOBS_MAX_LIMIT, JOBS_PAGE_SIZE } from '../store/jobSlice';

const LIVE_RELOAD_MS = 1500;

/** Days on screen at first, and how many more each "Show older" adds. */
const DAYS_PER_STEP = 3;

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Loads the jobs for the store's filters, and again when the server says one changed. */
function useLiveJobs() {
  const dispatch = useAppDispatch();
  const filters = useAppSelector((state) => state.jobs.filters);
  const liveVersion = useAppSelector((state) => state.jobs.liveVersion);
  const reloadTimer = useRef<number | null>(null);

  useEffect(() => {
    dispatch(fetchJobs());
  }, [dispatch, filters]);

  // A busy import sends many updates a second, so they share one reload.
  useEffect(() => {
    if (liveVersion === 0 || reloadTimer.current !== null) return;
    reloadTimer.current = window.setTimeout(() => {
      reloadTimer.current = null;
      dispatch(fetchJobs());
    }, LIVE_RELOAD_MS);
  }, [dispatch, liveVersion]);

  useEffect(
    () => () => {
      if (reloadTimer.current !== null) window.clearTimeout(reloadTimer.current);
      reloadTimer.current = null;
      dispatch(jobDetailsCleared());
      // The filters live in the store, so they'd still hide jobs on the next visit.
      dispatch(jobFiltersChanged({ errorCode: '', jobId: '' }));
    },
    [dispatch],
  );
}

/** The activity list: what's loaded, how it's filtered, which row is open and how many days show. */
export function useJobActivity() {
  const dispatch = useAppDispatch();
  const { list, listLoading, filters } = useAppSelector((state) => state.jobs);
  const [openRowId, setOpenRowId] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [show, setShow] = useState<ShowFilter>('all');
  const [source, setSource] = useState<SourceFilter>('all');
  const [daysShown, setDaysShown] = useState(DAYS_PER_STEP);
  const [searchParams] = useSearchParams();

  useLiveJobs();

  // A failure that's been fixed loses its chip, and with it the only way to
  // turn its filter off.
  useEffect(() => {
    if (list && filters.errorCode && !list.failures.some((failure) => failure.code === filters.errorCode)) {
      dispatch(jobFiltersChanged({ errorCode: '' }));
    }
  }, [dispatch, list, filters.errorCode]);

  const allRuns = useMemo(() => (list?.trees ?? []).flatMap((tree) => buildRun(tree) ?? []), [list?.trees]);
  const filtering = show !== 'all' || search.trim() !== '' || filters.errorCode !== '';
  // Filters look for particular items, so matches stay under their own run.
  const runs = useMemo(() => {
    const shown = allRuns.filter((run) => !isEmptySync(run) && (source === 'all' || runSource(run) === source));
    return filtering ? shown : mergeBySource(shown);
  }, [allRuns, filtering, source]);

  // ?job=<id> (from a notification) finds that job's message and opens it.
  const linkedJobId = searchParams.get('job');
  useEffect(() => {
    if (!linkedJobId || !UUID_PATTERN.test(linkedJobId)) return;
    setSearch(linkedJobId);
    dispatch(jobFiltersChanged({ jobId: linkedJobId }));
  }, [dispatch, linkedJobId]);
  useEffect(() => {
    if (!linkedJobId) return;
    const row = allRuns.flatMap((run) => run.rows).find((r) => rowJobs(r).some((job) => job.id === linkedJobId));
    if (row) setOpenRowId(row.jobs[0].id);
  }, [allRuns, linkedJobId]);

  const changeSearch = (value: string) => {
    setSearch(value);
    const jobId = UUID_PATTERN.test(value.trim()) ? value.trim() : '';
    if (jobId !== filters.jobId) dispatch(jobFiltersChanged({ jobId }));
  };

  const days = useMemo(() => splitByDay(runs), [runs]);
  const loaded = list?.trees?.length ?? 0;
  // Fewer than asked for means there's nothing further to get.
  const canLoadMore =
    (list?.total ?? 0) > loaded && loaded >= filters.limit && filters.limit < JOBS_MAX_LIMIT;
  // One more day than is on screen proves the last one shown is complete.
  const needsMore = listLoading === LoadingState.SUCCESS && canLoadMore && days.length <= daysShown;
  useEffect(() => {
    if (needsMore) {
      dispatch(jobFiltersChanged({ limit: Math.min(filters.limit + JOBS_PAGE_SIZE, JOBS_MAX_LIMIT) }));
    }
  }, [dispatch, needsMore, filters.limit]);

  return {
    runs,
    days: filtering ? days : days.slice(0, daysShown),
    hasOlder: canLoadMore || (!filtering && days.length > daysShown),
    showOlder: () => setDaysShown((count) => (filtering ? days.length : count) + DAYS_PER_STEP),
    filtering,
    search,
    changeSearch,
    show,
    setShow,
    source,
    setSource,
    openRowId,
    toggleRow: (id: string) => setOpenRowId((current) => (current === id ? null : id)),
  };
}

export type JobActivityState = ReturnType<typeof useJobActivity>;
