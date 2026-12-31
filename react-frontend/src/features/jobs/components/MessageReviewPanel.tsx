import type { ReactNode } from 'react';
import { readFrom } from '../messageRead';
import type { MessageReview } from '../types/job.types';
import { MessageFacts } from './MessageFacts';
import styles from './MessageReviewPanel.module.css';

/** A parked message in Review: why it waits, what it says and what was read from it. */
export function MessageReviewPanel({ reason, review, children }: { reason: string; review?: MessageReview; children: ReactNode }) {
  return (
    <div className={styles.review}>
      <p>{reason}</p>
      {review && <MessageFacts text={review.text} read={readFrom(undefined, review)} unsure={review.unsure} at="transaction.create" />}
      {children}
    </div>
  );
}
