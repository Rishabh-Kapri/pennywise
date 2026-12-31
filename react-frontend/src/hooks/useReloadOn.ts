import { useEffect, useRef } from 'react';

/**
 * Runs reload when version goes up, not on mount. With a delay, a burst of
 * changes shares one reload that long after its first.
 */
export function useReloadOn(version: number, reload: () => unknown, delayMs = 0) {
  const seen = useRef(version);
  const latest = useRef(reload);
  latest.current = reload;
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => {
    if (seen.current === version) return;
    seen.current = version;
    if (delayMs === 0) {
      void latest.current();
      return;
    }
    if (timer.current !== undefined) return;
    timer.current = window.setTimeout(() => {
      timer.current = undefined;
      void latest.current();
    }, delayMs);
  }, [version, delayMs]);

  useEffect(
    () => () => {
      window.clearTimeout(timer.current);
      timer.current = undefined;
    },
    [],
  );
}
