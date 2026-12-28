import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useEffect, useState } from 'react';
import { ArrowRight, ArrowsClockwise, CaretDown, CaretRight, ChatCenteredText, Code, EnvelopeSimple } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { Button, buttonClassName } from '@/components/common';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { toast } from '@/utils';
import { useRerun, type RerunOptions } from '../hooks/useRerun';
import type { ReviewActions } from '../hooks/useReviewActions';
import { formatAgo } from '../jobTime';
import { continueMessage, createFromReview, dismissMessage, rerunMessages, samePayment } from '../reviewApi';
import { canContinueReview, choosableAccounts, choosableCategories, prefill, toChoice, type ReviewForm } from '../reviewForm';
import { reviewTitle } from '../reviewTitle';
import type { InboundMessage } from '../types/job.types';
import { MessageReviewPanel } from './MessageReviewPanel';
import { RefetchGmail } from './RefetchGmail';
import { RerunPicker } from './RerunPicker';
import { ReviewFormFields } from './ReviewFormFields';
import parts from './JobParts.module.css';
import styles from './ReviewItem.module.css';

const SOURCE_ICON = { email: EnvelopeSimple, sms: ChatCenteredText, api: Code } as const;

/** What the model said and what failed, beyond the reason above. */
function Explanation({ message }: { message: InboundMessage }) {
  const review = message.review;
  if (!review) return null;
  const suggestion = review.suggestion;
  return (
    <>
      {suggestion?.reasoning && (
        <p className={styles.note}>
          <span className={parts.muted}>The model said: </span>
          {suggestion.reasoning}
        </p>
      )}
      {review.error && <pre className={styles.error}>{review.error}</pre>}
    </>
  );
}

interface Props {
  message: InboundMessage;
  open: boolean;
  onToggle: () => void;
  selected: boolean;
  onSelect: (on: boolean) => void;
  actions: ReviewActions;
  rerunOptions: RerunOptions;
}

export function ReviewItem({ message, open, onToggle, selected, onSelect, actions, rerunOptions }: Props) {
  const { busy, run } = actions;
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const [form, setForm] = useState<ReviewForm | null>(null);
  const rerun = useRerun(rerunOptions);
  const review = message.review;
  const Icon = SOURCE_ICON[message.source as keyof typeof SOURCE_ICON] ?? EnvelopeSimple;

  // Filled once it opens, from what the pipeline knew then.
  useEffect(() => {
    if (open && !form) setForm(prefill(message, choosableAccounts(accounts), choosableCategories(categories)));
  }, [open, form, message, accounts, categories]);

  const create = () => {
    if (!form) return;
    const choice = toChoice(form);
    if (typeof choice === 'string') {
      toast.error(choice);
      return;
    }
    void run(() => createFromReview(message.id, choice), 'Creating the transaction', "Couldn't create it");
  };

  const dismiss = () => {
    if (!window.confirm("Mark this as not a transaction? It won't come back here.")) return;
    void run(() => dismissMessage(message.id), 'Dismissed', "Couldn't dismiss it");
  };

  const runAgain = () =>
    void run(
      async () => {
        const result = await rerunMessages({ messageIds: [message.id], ...rerun.choice });
        if (result.queued === 0) throw new Error(result.skipped[0]?.reason ?? 'It was skipped.');
      },
      'Running it again',
      "Couldn't run it again",
    );

  const continueButton = (label: string) => (
    <Button
      variant="secondary"
      disabled={busy}
      onClick={() => void run(() => continueMessage(message.id), 'Carrying on', "Couldn't continue it")}>
      <ArrowRight size={16} />
      {label}
    </Button>
  );

  return (
    <li className={styles.item}>
      <div className={styles.itemRow}>
        {canEdit && (
          <input
            type="checkbox"
            className={styles.check}
            aria-label={`Select ${reviewTitle(message)}`}
            checked={selected}
            onChange={(event) => onSelect(event.target.checked)}
          />
        )}
        <button type="button" className={styles.itemButton} aria-expanded={open} onClick={onToggle}>
          {open ? <CaretDown size={14} aria-hidden /> : <CaretRight size={14} aria-hidden />}
          <Icon size={16} className={parts.muted} aria-hidden />
          <span className={styles.itemTitle}>{reviewTitle(message)}</span>
          {review?.entities?.account && (
            <span className={`${styles.itemMeta} ${styles.itemAccount}`}>{review.entities.account}</span>
          )}
          <span className={styles.itemMeta}>{formatAgo(message.reportedAt)}</span>
        </button>
      </div>

      {open && (
        <div className={styles.detail}>
          <MessageReviewPanel reason={message.reason ?? ''} review={review} loading={false}>
            <Explanation message={message} />
          </MessageReviewPanel>

          {canEdit && (
            <div className={styles.side}>
              {review?.draft && form ? (
                <>
                  {review.reason === 'possible_duplicate' && review.duplicateOf && (
                    <div className={parts.actions}>
                      <Button
                        variant="primary"
                        disabled={busy}
                        onClick={() =>
                          void run(() => samePayment(message.id), 'Linked to the payment you have', "Couldn't link it")
                        }>
                        Same payment
                      </Button>
                      <Link className={buttonClassName({ variant: 'secondary' })} to={`/transactions/${review.duplicateOf}`}>
                        View it
                      </Link>
                    </div>
                  )}
                  {form.requiresINR && <p>Enter the amount charged or received in INR.</p>}
                  <ReviewFormFields form={form} onChange={setForm} />
                  <div className={parts.actions}>
                    <Button variant={review.duplicateOf ? 'secondary' : 'primary'} disabled={busy} onClick={create}>
                      Create transaction
                    </Button>
                    {canContinueReview(review) &&
                      continueButton(review.reason === 'possible_duplicate' ? 'Continue anyway' : 'Continue as read')}
                  </div>
                </>
              ) : (
                <>
                  <p className={parts.muted}>
                    Its details weren't read. Run it again, or add it on the Transactions page and mark this not a
                    transaction.
                  </p>
                  {canContinueReview(review) && <div className={parts.actions}>{continueButton('Continue')}</div>}
                </>
              )}

              <div className={parts.actions}>
                <RefetchGmail messages={[message]} actions={actions} />
                <RerunPicker rerun={rerun} />
                <Button variant="secondary" disabled={busy} onClick={runAgain}>
                  <ArrowsClockwise size={16} />
                  Run again
                </Button>
              </div>
              <Button variant="ghost" size="sm" disabled={busy} onClick={dismiss}>
                Not a transaction
              </Button>
            </div>
          )}
        </div>
      )}
    </li>
  );
}
