import { useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { toast } from '@/utils';
import { createFromReview, dismissMessage, rerunMessages } from '../reviewApi';
import { needsINR, choosableAccounts, choosableCategories, prefill, toChoice, type ReviewForm } from '../reviewForm';
import type { InboundMessage } from '../types/job.types';
import { useRerun, type RerunOptions } from './useRerun';
import type { ReviewActions } from './useReviewActions';

export type BulkReview = ReturnType<typeof useBulkReview>;

/** What can be done to every ticked message at once, and the choices it is done with. */
export function useBulkReview(
  messages: InboundMessage[],
  actions: ReviewActions,
  rerunOptions: RerunOptions,
  onClear: () => void,
) {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const rerun = useRerun(rerunOptions);
  const [form, setForm] = useState<ReviewForm>({
    payeeName: '',
    categoryId: '',
    accountId: '',
    amount: '',
    direction: 'debit',
    date: '',
  });

  const settle = async (work: (message: InboundMessage) => Promise<unknown>, verb: string) => {
    await actions.runEach(messages, work, verb);
    onClear();
  };

  const create = () => {
    if (!form.payeeName.trim() || !form.categoryId) {
      toast.error('Enter a payee and choose a category.');
      return;
    }
    void settle(async (message) => {
      if (needsINR(message.review)) throw new Error('Open this message and enter the amount in INR.');
      if (!message.review?.draft) throw new Error("its details weren't read");
      const own = prefill(message, choosableAccounts(accounts), choosableCategories(categories));
      const choice = toChoice({ ...own, payeeName: form.payeeName, categoryId: form.categoryId });
      if (typeof choice === 'string') throw new Error(choice);
      await createFromReview(message.id, choice);
    }, 'Creating');
  };

  const dismiss = () => {
    if (!window.confirm(`Mark ${messages.length} as not transactions? They won't come back here.`)) return;
    void settle((message) => dismissMessage(message.id), 'Dismissed');
  };

  const runAgain = () =>
    void actions.run(
      async () => {
        const result = await rerunMessages({
          messageIds: messages.map((m) => m.id),
          ...rerun.choice,
        });
        onClear();
        if (result.skipped.length > 0) {
          toast.error(`${result.skipped.length} weren't run again`, {
            description: result.skipped
              .slice(0, 3)
              .map((s) => s.reason)
              .join('\n'),
          });
        }
        if (result.queued === 0) throw new Error('None could be run again.');
      },
      'Running them again',
      "Couldn't run them again",
    );

  return { form, setForm, rerun, create, dismiss, runAgain };
}
