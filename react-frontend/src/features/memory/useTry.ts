import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient, errorMessage } from '@/utils';
import type { TryKind, TryStep } from './tryOut';

export interface TryRequest {
  kind: TryKind;
  /** By step. A step left out uses what the budget is set up with. */
  models: Record<string, string>;
  source?: 'sms' | 'email';
  subject?: string;
  text?: string;
  shop?: string;
  items?: { name: string; amount: number }[];
  /** Base64. */
  files?: string[];
}

export interface TryRun {
  id: number;
  kind: TryKind;
  /** What was tried, and the models picked for it. */
  title: string;
  models: string[];
  steps: TryStep[];
  running: boolean;
  error?: string;
}

/** Earlier runs kept to compare with. They go when the page closes. */
const KEPT = 5;

export function useTry() {
  const [runs, setRuns] = useState<TryRun[]>([]);
  const stopper = useRef<AbortController | null>(null);
  const lastId = useRef(0);

  useEffect(() => () => stopper.current?.abort(), []);

  const start = useCallback(async (request: TryRequest, title: string, models: string[]) => {
    stopper.current?.abort();
    const control = new AbortController();
    stopper.current = control;
    const id = ++lastId.current;
    const change = (next: (run: TryRun) => TryRun) => setRuns((all) => all.map((run) => (run.id === id ? next(run) : run)));
    setRuns((all) => [{ id, kind: request.kind, title, models, steps: [], running: true }, ...all].slice(0, KEPT));
    let error: string | undefined;
    try {
      await apiClient.postLines<TryStep>(
        'memory/try',
        request,
        // A step is told when it starts and again when it ends.
        (step) => change((run) => ({ ...run, steps: [...run.steps.filter((s) => s.step !== step.step), step] })),
        control.signal,
      );
    } catch (err) {
      error = control.signal.aborted ? 'Stopped.' : errorMessage(err, 'The connection was lost. Try again.');
    }
    change((run) => ({ ...run, running: false, error, steps: run.steps.filter((s) => s.state !== 'running') }));
  }, []);

  const stop = useCallback(() => stopper.current?.abort(), []);
  return { runs, start, stop, running: runs.some((run) => run.running) };
}
