import { ArrowsClockwise } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import type { BulkReview } from '../hooks/useBulkReview';
import type { ReviewActions } from '../hooks/useReviewActions';
import type { InboundMessage } from '../types/job.types';
import { RefetchGmail } from './RefetchGmail';
import { RerunPicker } from './RerunPicker';
import { ReviewFormFields } from './ReviewFormFields';
import parts from './JobParts.module.css';
import styles from './BulkReviewBar.module.css';

interface Props {
  messages: InboundMessage[];
  bulk: BulkReview;
  actions: ReviewActions;
  onDeselect: (ids: string[]) => void;
  onClear: () => void;
}

export function BulkReviewBar({ messages, bulk, actions, onDeselect, onClear }: Props) {
  const { busy } = actions;

  return (
    <div className={styles.bar} role="region" aria-label="Selected messages">
      <strong>{messages.length} selected</strong>
      <ReviewFormFields form={bulk.form} onChange={bulk.setForm} bulk />
      <div className={parts.actions}>
        <Button variant="primary" disabled={busy} onClick={bulk.create}>
          Create {messages.length}
        </Button>
        <RefetchGmail messages={messages} actions={actions} onQueued={onDeselect} />
        <RerunPicker rerun={bulk.rerun} />
        <Button variant="secondary" disabled={busy} onClick={bulk.runAgain}>
          <ArrowsClockwise size={16} />
          Run again
        </Button>
        <Button variant="ghost" size="sm" disabled={busy} onClick={bulk.dismiss}>
          Not transactions
        </Button>
        <Button variant="ghost" size="sm" disabled={busy} onClick={onClear}>
          Clear
        </Button>
      </div>
    </div>
  );
}
