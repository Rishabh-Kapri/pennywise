import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Bell, ChatCenteredText, EnvelopeSimple, Code } from '@phosphor-icons/react';
import { Popover } from '@/components/common/Popover/Popover';
import { formatCurrency } from '@/utils/format';
import { formatAgo } from '../jobTime';
import { useReviewInbox } from '../hooks/useReviewInbox';
import { useAlerts, type Alert } from '@/features/alerts/useAlerts';
import type { InboundMessage } from '../types/job.types';
import styles from './ReviewBell.module.css';

const SOURCE_ICON = { email: EnvelopeSimple, sms: ChatCenteredText, api: Code } as const;

/** "Swiggy · ₹420", else the message's first line. */
function title(message: InboundMessage): string {
  const e = message.review?.entities;
  if (e?.merchant && e.amount) return `${e.merchant} · ${formatCurrency(e.amount)}`;
  if (e?.merchant) return e.merchant;
  const firstLine = message.review?.text?.split('\n').find((line) => line.trim() !== '');
  return firstLine?.trim() || 'A bank message';
}

const ALERT_LINK: Record<Alert['kind'], string> = {
  bill: '/settings?section=bills',
  card: '/settings?section=bills',
  repeat: '/settings?section=bills',
  owed: '/settings?section=owed',
  sync: '/settings?section=mail',
  review: '/plan?tab=month',
};

/**
 * The navbar's notifications: reminders about payments, and bank messages the
 * pipeline parked for a person (`needs_review`). A reminder opens the screen
 * that settles it; a message opens Settings → Jobs → Review.
 */
export function ReviewBell() {
  const navigate = useNavigate();
  const { items, count } = useReviewInbox();
  const { alerts, unread, reload, markRead } = useAlerts();
  const waiting = count + unread;
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);

  const go = (to: string) => {
    setOpen(false);
    navigate(to);
  };

  const label = waiting === 0 ? 'Notifications' : `Notifications: ${waiting} waiting`;

  return (
    <>
      <button
        ref={trigger}
        type="button"
        className={styles.bell}
        aria-label={label}
        title={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => {
          if (!open) reload();
          setOpen(!open);
        }}
      >
        <Bell size={18} weight={open ? 'fill' : 'regular'} />
        {waiting > 0 && <span className={styles.badge}>{waiting > 99 ? '99+' : waiting}</span>}
      </button>
      <Popover
        id="review-bell"
        isOpen={open}
        triggerRef={trigger}
        onClose={() => setOpen(false)}
        width={340}
        alignment="end"
        className={styles.panel}
      >
        {alerts.length > 0 && (
          <>
            <div className={styles.header}>
              <span>Reminders</span>
              {unread > 0 && (
                <button type="button" className={styles.markRead} onClick={() => markRead()}>
                  Mark all read
                </button>
              )}
            </div>
            <ul className={styles.list}>
              {alerts.map((a) => (
                <li key={a.id}>
                  <button
                    type="button"
                    className={styles.item}
                    onClick={() => {
                      markRead(a.id);
                      go(ALERT_LINK[a.kind]);
                    }}
                  >
                    <span className={a.read ? styles.readDot : styles.dot} aria-label={a.read ? undefined : 'Unread'} />
                    <span className={styles.itemText}>
                      <span className={styles.itemTitle}>{a.title}</span>
                      <span className={styles.itemReason}>{a.body}</span>
                    </span>
                    <span className={styles.itemTime}>{formatAgo(a.createdAt)}</span>
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
        <div className={styles.header}>
          <span>To review</span>
          {count > 0 && <span className={styles.count}>{count}</span>}
        </div>
        {items.length === 0 ? (
          <p className={styles.empty}>No messages waiting. Messages the pipeline isn't sure about show up here.</p>
        ) : (
          <ul className={styles.list}>
            {items.map((message) => {
              const Icon = SOURCE_ICON[message.source as keyof typeof SOURCE_ICON] ?? EnvelopeSimple;
              return (
                <li key={message.id}>
                  <button
                    type="button"
                    className={styles.item}
                    onClick={() => go('/settings?section=jobs&view=review')}
                  >
                    <Icon size={16} className={styles.itemIcon} aria-hidden="true" />
                    <span className={styles.itemText}>
                      <span className={styles.itemTitle}>{title(message)}</span>
                      {message.reason && <span className={styles.itemReason}>{message.reason}</span>}
                    </span>
                    <span className={styles.itemTime}>{formatAgo(message.reportedAt)}</span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
        <button type="button" className={styles.footer} onClick={() => go('/settings?section=jobs&view=review')}>
          Open Review
        </button>
      </Popover>
    </>
  );
}
