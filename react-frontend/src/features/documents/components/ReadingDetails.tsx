import { useState } from 'react';
import { ReceiptIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { rupees } from '@/features/transactions/split';
import { getLocaleDate } from '@/utils/date.utils';
import { extraNote, isPending, itemNote, ITEMS_SHOWN, readingText, readLabel, type DocumentReading } from '../reading';
import styles from './ReadingDetails.module.css';

/** What was read off a receipt: the shop, each item with its category, and the total. */
export function ReadingDetails({ reading, canEdit, onRead }: { reading: DocumentReading; canEdit: boolean; onRead: () => void }) {
  const [all, setAll] = useState(false);
  const { status, items = [], extras = [] } = reading;
  const shown = all ? items : items.slice(0, ITEMS_SHOWN);
  const title = status === 'ready' ? [reading.shop, reading.date && getLocaleDate(reading.date, { day: 'numeric', month: 'short', year: 'numeric' }, ['en-GB'])].filter(Boolean).join(' · ') : '';

  return (
    <div className={styles.reading}>
      <div className={styles.head}>
        <div>
          {title && <div className={styles.shop}>{title}</div>}
          <div className={status === 'failed' ? styles.problem : styles.note} role="status">
            {readingText(reading)}
          </div>
        </div>
        {canEdit && !isPending(reading) && (
          <Button variant={status === 'ready' ? 'ghost' : 'secondary'} size="sm" onClick={onRead}>
            <ReceiptIcon size={14} />
            {readLabel(reading)}
          </Button>
        )}
      </div>

      {status === 'ready' && items.length > 0 && (
        <ul className={styles.items}>
          {shown.map((item, index) => (
            <li key={index} className={styles.item}>
              <span className={styles.name}>
                {item.name}
                {itemNote(item) && <span className={styles.note}>{itemNote(item)}</span>}
              </span>
              <span className={styles.number}>{rupees(item.amount)}</span>
            </li>
          ))}
          {(all || items.length <= ITEMS_SHOWN) &&
            extras.map((extra, index) => (
              <li key={`extra-${index}`} className={`${styles.item} ${styles.note}`}>
                <span className={styles.name}>
                  {extra.name}
                  {extraNote(extra) && <span>{extraNote(extra)}</span>}
                </span>
                <span className={styles.number}>{rupees(extra.amount)}</span>
              </li>
            ))}
          {Boolean(reading.total) && (
            <li className={`${styles.item} ${styles.total}`}>
              <span>Total</span>
              <span className={styles.number}>{rupees(reading.total ?? 0)}</span>
            </li>
          )}
        </ul>
      )}
      {items.length > ITEMS_SHOWN && (
        <button type="button" className={styles.more} onClick={() => setAll((now) => !now)}>
          {all ? 'Show less' : `Show all ${items.length} items`}
        </button>
      )}
      {status === 'ready' && reading.problem && <p className={styles.problem}>{reading.problem}</p>}
    </div>
  );
}
