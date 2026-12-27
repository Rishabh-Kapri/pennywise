import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useEffect, useMemo, useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { useBulkReview } from '../hooks/useBulkReview';
import { useRerunOptions } from '../hooks/useRerun';
import { useReviewActions } from '../hooks/useReviewActions';
import { useReviewInbox } from '../hooks/useReviewInbox';
import { REVIEW_LIMIT } from '../reviewApi';
import { REASON_LABELS, reasonOf, type ReasonGroup } from '../reviewForm';
import type { InboundMessage } from '../types/job.types';
import { BulkReviewBar } from './BulkReviewBar';
import { ReviewItem } from './ReviewItem';
import parts from './JobParts.module.css';
import view from './ReviewView.module.css';

/**
 * Review: every bank message parked for a person, grouped by why. Each opens
 * beside a form filled from what the pipeline read, so it can be created,
 * carried on, run again (from a step, with another model) or dismissed without
 * leaving the page. Several can be settled at once.
 */
export function ReviewView() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const { items, count, loaded, reload } = useReviewInbox(REVIEW_LIMIT);
  const [openId, setOpenId] = useState<string | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const chosen = items.filter((m) => selected.has(m.id));
  const clear = () => setSelected(new Set());
  const actions = useReviewActions(reload);
  const rerunOptions = useRerunOptions(canEdit);
  const bulk = useBulkReview(chosen, actions, rerunOptions, clear);

  // Selections of messages that have left Review go with them.
  useEffect(() => {
    setSelected((current) => {
      const ids = new Set(items.map((m) => m.id));
      const kept = new Set([...current].filter((id) => ids.has(id)));
      return kept.size === current.size ? current : kept;
    });
  }, [items]);

  const groups = useMemo(() => {
    const byReason = new Map<ReasonGroup, InboundMessage[]>();
    for (const message of items) {
      const reason = reasonOf(message);
      byReason.set(reason, [...(byReason.get(reason) ?? []), message]);
    }
    return (Object.keys(REASON_LABELS) as ReasonGroup[]).flatMap((reason) => {
      const messages = byReason.get(reason);
      return messages ? [{ reason, messages }] : [];
    });
  }, [items]);

  const select = (ids: string[], on: boolean) =>
    setSelected((current) => {
      const next = new Set(current);
      for (const id of ids) {
        if (on) next.add(id);
        else next.delete(id);
      }
      return next;
    });

  if (!loaded) return <div className={parts.empty}>Loading…</div>;
  if (items.length === 0) {
    return <div className={parts.empty}>Nothing to review. Messages the pipeline isn't sure about show up here.</div>;
  }

  return (
    <div className={view.root}>
      <p className={parts.muted}>
        {count > items.length ? `The newest ${items.length} of ${count} to review.` : `${count} to review.`}
      </p>

      {canEdit && chosen.length > 0 && (
        <BulkReviewBar
          messages={chosen}
          bulk={bulk}
          actions={actions}
          onDeselect={(ids) => select(ids, false)}
          onClear={clear}
        />
      )}

      {groups.map(({ reason, messages }) => {
        const all = messages.every((m) => selected.has(m.id));
        return (
          <section key={reason} className={view.group}>
            <header className={view.groupHeader}>
              {canEdit && (
                <input
                  type="checkbox"
                  className={view.check}
                  aria-label={`Select every message under ${REASON_LABELS[reason]}`}
                  checked={all}
                  onChange={(event) => select(messages.map((m) => m.id), event.target.checked)}
                />
              )}
              <h3>{REASON_LABELS[reason]}</h3>
              <span className={parts.muted}>{messages.length}</span>
            </header>
            <ul className={view.list}>
              {messages.map((message) => (
                <ReviewItem
                  key={`${message.id}:${message.reportJobId}`}
                  message={message}
                  open={openId === message.id}
                  onToggle={() => setOpenId((current) => (current === message.id ? null : message.id))}
                  selected={selected.has(message.id)}
                  onSelect={(on) => select([message.id], on)}
                  actions={actions}
                  rerunOptions={rerunOptions}
                />
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
