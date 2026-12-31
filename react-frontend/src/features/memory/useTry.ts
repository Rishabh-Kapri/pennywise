import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient, errorMessage } from '@/utils';
import type { FileKind, TryStep } from './tryOut';

/** A model, and the way to use it when a step has several. */
export interface Pick {
  model: string;
  adapter?: string;
}

export interface TryRequest {
  /** `receipt` is a typed one. */
  kind: 'message' | 'file' | 'receipt' | 'words' | 'cases';
  /** By step. A step left out uses what the budget is set up with. */
  models: Record<string, Pick>;
  source?: 'sms' | 'email';
  subject?: string;
  text?: string;
  shop?: string;
  items?: { name: string; amount: number }[];
  /** Base64. */
  files?: string[];
  as?: FileKind;
  password?: string;
  /** Base64 of the bank's own CSV of the statement, to compare with. */
  bankCsv?: string;
  /** A model weighs `events` and `place`, instead of choosing the way it is done today. */
  agent?: boolean;
  events?: string[];
  place?: string;
  /** The picked cloud models see everything: the made-up cases, or the person's own text. */
  full?: boolean;
}

export interface TryRun {
  id: number;
  request: TryRequest;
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
    setRuns((all) => [{ id, request, title, models, steps: [], running: true }, ...all].slice(0, KEPT));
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
