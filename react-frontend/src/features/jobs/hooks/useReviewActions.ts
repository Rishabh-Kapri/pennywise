import { useState } from 'react';
import { errorMessage, toast } from '@/utils';
import { reviewTitle } from '../reviewTitle';
import type { InboundMessage } from '../types/job.types';

export type ReviewActions = ReturnType<typeof useReviewActions>;

/** Runs what is done to messages, one at a time, and reloads the inbox after. */
export function useReviewActions(reload: () => void) {
  const [busy, setBusy] = useState(false);

  /** Resolves false when it failed. */
  const run = async (work: () => Promise<unknown>, done: string, failed: string) => {
    setBusy(true);
    try {
      await work();
      toast.success(done);
      return true;
    } catch (err) {
      toast.error(failed, { description: errorMessage(err, 'Please try again.') });
      return false;
    } finally {
      setBusy(false);
      reload();
    }
  };

  /** One request each, so one bad message doesn't stop the rest. */
  const runEach = async (
    messages: InboundMessage[],
    work: (message: InboundMessage) => Promise<unknown>,
    verb: string,
  ) => {
    setBusy(true);
    let done = 0;
    const problems: string[] = [];
    for (const message of messages) {
      try {
        await work(message);
        done++;
      } catch (err) {
        problems.push(`${reviewTitle(message)}: ${errorMessage(err, 'it failed')}`);
      }
    }
    setBusy(false);
    reload();
    if (done > 0) toast.success(`${verb} ${done} of ${messages.length}`);
    if (problems.length > 0) {
      toast.error(`${problems.length} couldn't be done`, { description: problems.slice(0, 3).join('\n') });
    }
  };

  return { busy, run, runEach };
}
