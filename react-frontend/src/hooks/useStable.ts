import { useCallback, useLayoutEffect, useRef } from 'react';

/** The same function every render, calling the latest one: lets memoised rows skip re-rendering. */
export function useStable<A extends unknown[], R>(fn: (...args: A) => R): (...args: A) => R {
  const ref = useRef(fn);
  useLayoutEffect(() => {
    ref.current = fn;
  });
  return useCallback((...args: A) => ref.current(...args), []);
}
