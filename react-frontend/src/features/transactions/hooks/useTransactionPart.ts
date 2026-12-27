import { useEffect, useState } from 'react';
import { apiClient } from '@/utils';

/** Something loaded for one open transaction. No path means it isn't saved yet, so there is nothing to load. */
export function useTransactionPart<T>(path: string | undefined, failure: string) {
  const [data, setData] = useState<T | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setError(null);
    if (!path) {
      setData(null);
      setIsLoading(false);
      return;
    }

    let ignore = false;
    setIsLoading(true);
    apiClient
      .get<T>(path)
      .then((loaded) => {
        if (!ignore) setData(loaded);
      })
      .catch((err: unknown) => {
        if (ignore) return;
        setData(null);
        setError(err instanceof Error ? err.message : failure);
      })
      .finally(() => {
        if (!ignore) setIsLoading(false);
      });

    return () => {
      ignore = true;
    };
  }, [path, failure]);

  return { data, isLoading, error };
}
