import { useEffect, useState } from 'react';

const TICK = 48;

/** Counts up to `end`, about 21 a second, and stays there. With reduced motion it's there from the start. */
export function useTicks(end: number): number {
  const [tick, setTick] = useState(() => (window.matchMedia('(prefers-reduced-motion: reduce)').matches ? end : 0));
  const done = tick >= end;
  useEffect(() => {
    if (done) return;
    const timer = setInterval(() => setTick((t) => t + 1), TICK);
    return () => clearInterval(timer);
  }, [done]);
  return tick;
}
