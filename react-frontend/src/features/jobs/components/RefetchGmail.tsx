import { EnvelopeSimple } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { isOwner } from '@/features/sharing/types';
import { errorMessage, toast } from '@/utils';
import type { ReviewActions } from '../hooks/useReviewActions';
import { rerunMessages } from '../reviewApi';
import type { InboundMessage } from '../types/job.types';

interface Props {
  messages: InboundMessage[];
  actions: ReviewActions;
  onQueued?: (ids: string[]) => void;
}

/** Reads the Gmail messages again from the mailbox. Only the budget's owner has the mailbox. */
export function RefetchGmail({ messages, actions, onQueued }: Props) {
  const budget = useAppSelector(selectSelectedBudget);
  const gmail = messages.filter((m) => m.source === 'email' && m.provider === 'gmail');
  if (!isOwner(budget?.role) || !gmail.length) return null;

  const refetch = async () => {
    const queued: string[] = [];
    const failures: string[] = [];
    // Keep requests short and isolate failures when a mailbox is unavailable.
    for (let i = 0; i < gmail.length; i += 4) {
      await Promise.all(gmail.slice(i, i + 4).map(async ({ id }) => {
        try {
          const result = await rerunMessages({ messageIds: [id], from: 'check', refetchGmail: true });
          if (result.queued) queued.push(id);
          else failures.push(result.skipped[0]?.reason ?? 'Message skipped.');
        } catch (err) {
          failures.push(errorMessage(err, 'Check your Gmail connection.'));
        }
      }));
    }
    if (!queued.length) throw new Error(failures[0]);
    onQueued?.(queued);
    if (failures.length) toast.error(`${failures.length} skipped`, { description: failures[0] });
  };

  return (
    <Button
      variant="secondary"
      disabled={actions.busy}
      onClick={() =>
        void actions.run(refetch, 'Gmail messages queued for processing', "Couldn't re-fetch from Gmail")
      }>
      <EnvelopeSimple size={16} />
      Re-fetch from Gmail{messages.length > 1 ? ` (${gmail.length})` : ''}
    </Button>
  );
}
