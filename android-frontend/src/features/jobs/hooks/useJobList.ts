import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient } from '../../../utils/api';
import { errorText } from '../../../utils/errors';
import type { JobList } from '../types';
import { useJobsChanged } from './useJobsChanged';

export const PAGE_SIZE = 30;

/** One page of the job queue, narrowed to an error code or a single job, kept fresh as jobs change. */
export function useJobList(jobId: string) {
  const [list, setList] = useState<JobList | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [errorCode, setErrorCode] = useState('');
  const [offset, setOffset] = useState(0);

  const request = useRef(0);
  const load = useCallback(async () => {
    const id = ++request.current;
    const params = new URLSearchParams({ limit: String(PAGE_SIZE) });
    if (errorCode) params.set('errorCode', errorCode);
    if (jobId) params.set('jobId', jobId);
    if (offset) params.set('offset', String(offset));
    try {
      const next = await apiClient.get<JobList>(`jobs?${params.toString()}`);
      // A slower answer to an older page or filter doesn't replace a newer one.
      if (id !== request.current) return;
      setList(next);
      setError(null);
    } catch (err) {
      if (id === request.current) setError(errorText(err, 'Failed to load jobs'));
    }
  }, [errorCode, jobId, offset]);

  // useJobsChanged does the first load; this one is for a new page or filter.
  const loadedWith = useRef(load);
  useEffect(() => {
    if (loadedWith.current === load) return;
    loadedWith.current = load;
    void load();
  }, [load]);
  useJobsChanged(load);

  // A failure that's been fixed loses its chip, and with it the way to turn its filter off.
  useEffect(() => {
    if (list && errorCode && !list.failures.some((failure) => failure.code === errorCode)) setErrorCode('');
  }, [list, errorCode]);

  const refresh = async () => {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  };

  const filterByError = (code: string) => {
    setOffset(0);
    setErrorCode(code);
  };

  return {
    list,
    error,
    errorCode,
    filterByError,
    offset,
    setOffset,
    refreshing,
    refresh,
    reload: () => void load()
  };
}
