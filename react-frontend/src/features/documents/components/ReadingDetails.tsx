import { useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { ReceiptIcon } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { rupees } from '@/features/transactions/split';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { isOwner } from '@/features/sharing/types';
import { getLocaleDate } from '@/utils/date.utils';
import { canPickModel, extraNote, isPending, itemNote, ITEMS_SHOWN, PICK_LABEL, readingText, readLabel, type DocumentReading, type ReadWith } from '../reading';
import { ReadingRunDetails } from './ReadingRunDetails';
import { ReadWithModel } from './ReadWithModel';
import styles from './ReadingDetails.module.css';

/** What was read off a receipt: the shop, each item with its category, and the total. */
export function ReadingDetails({ reading, canEdit, onRead }: { reading: DocumentReading; canEdit: boolean; onRead: (pick?: ReadWith) => void }) {
  const [all, setAll] = useState(false);
  const [picking, setPicking] = useState(false);
  // The models are the owner's, and so is what they may be sent.
  const owner = isOwner(useAppSelector(selectSelectedBudget)?.role);
  const canPick = canEdit && owner && canPickModel(reading);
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
        <div className={styles.actions}>
          {canPick && (
            <Button variant="ghost" size="sm" aria-expanded={picking} onClick={() => setPicking((now) => !now)}>
              {PICK_LABEL}
            </Button>
          )}
          {canEdit && !isPending(reading) && (
            <Button variant={status === 'ready' ? 'ghost' : 'secondary'} size="sm" onClick={() => onRead()}>
              <ReceiptIcon size={14} />
              {readLabel(reading)}
            </Button>
          )}
        </div>
      </div>

      {picking && canPick && (
        <ReadWithModel
          onClose={() => setPicking(false)}
          onRead={(pick) => {
            setPicking(false);
            onRead(pick);
          }}
        />
      )}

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
      {reading.run && <ReadingRunDetails run={reading.run} />}
    </div>
  );
}
