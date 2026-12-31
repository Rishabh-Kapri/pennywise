import { useCallback, useEffect, useRef } from 'react';
import { AppState } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import { useAppSelector } from '../../../app/hooks';

/** Which jobs to follow: all of them, or those reading statements or receipts. */
type Follow = 'liveVersion' | 'statementVersion' | 'receiptVersion';

/** A running pipeline sends updates in bursts; one reload answers them all. */
const RELOAD_MS = 2000;

/**
 * Calls `reload` when the screen is shown, when the app comes back to the
 * front, and at most every RELOAD_MS while jobs change. A hidden screen does
 * nothing: it reloads when it's shown again.
 */
export function useJobsChanged(reload: () => void, follow: Follow = 'liveVersion') {
  const version = useAppSelector((state) => state.jobs[follow]);
  const latest = useRef(reload);
  latest.current = reload;
  const focused = useRef(false);
  const seen = useRef(version);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useFocusEffect(
    useCallback(() => {
      focused.current = true;
      latest.current();
      const subscription = AppState.addEventListener('change', (state) => {
        if (state === 'active') latest.current();
      });
      return () => {
        focused.current = false;
        subscription.remove();
        if (timer.current) clearTimeout(timer.current);
        timer.current = null;
      };
    }, [])
  );

  useEffect(() => {
    if (version === seen.current) return;
    seen.current = version;
    // Not restarted by each update, or a long run would never show.
    if (!focused.current || timer.current) return;
    timer.current = setTimeout(() => {
      timer.current = null;
      latest.current();
    }, RELOAD_MS);
  }, [version]);
}
