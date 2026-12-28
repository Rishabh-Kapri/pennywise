import { useId, useState } from 'react';
import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import { shortDay } from '@/utils/date.utils';
import { EditOnly } from '../sharing/EditOnly';
import type { ExpectedPayments, RefundNotice } from './useExpectedPayments';
import styles from './Owed.module.css';

/** A refund a shop wrote about: which payment it's for, and whether to expect it. */
export function RefundNoticeCard({ n, h }: { n: RefundNotice; h: ExpectedPayments }) {
  const [picked, setPicked] = useState(n.likely);
  const group = useId();
  // With nothing to choose from there is nothing to ask.
  const purchase = n.purchases.length ? picked : '';
  return (
    <section className={`${styles.section} ${styles.card}`} aria-label={`${n.party} says ${formatCurrency(n.amount)} is coming back`}>
      <div className={styles.row}>
        <span className={styles.name}>{n.party} says money is coming back</span>
        <span className={styles.amount}>{formatCurrency(n.amount)}</span>
      </div>
      <span className={styles.muted}>
        From a message on {shortDay(n.receivedOn)}
        {n.reference && ` · Ref ${n.reference}`}
        {n.dueDate && ` · Expected by ${shortDay(n.dueDate)}`}
      </span>
      <EditOnly>
        {n.purchases.length > 0 ? (
          <fieldset className={styles.choices}>
            <legend className={styles.muted}>Which payment is it for?</legend>
            {n.purchases.map((p) => (
              <label key={p.id} className={styles.check}>
                <input type="radio" name={group} checked={picked === p.id} onChange={() => setPicked(p.id)} />
                {formatCurrency(-p.amount)} to {p.payee || p.account} on {shortDay(p.date)}
              </label>
            ))}
            <label className={styles.check}>
              <input type="radio" name={group} checked={picked === ''} onChange={() => setPicked('')} />
              None of these
            </label>
          </fieldset>
        ) : (
          <span className={styles.muted}>No payment to {n.party} of at least this much was found. You can still expect it.</span>
        )}
        <div className={styles.actions}>
          <Button size="sm" disabled={h.busy || purchase === undefined} onClick={() => void h.acceptNotice(n, purchase ?? '')}>
            Expect it
          </Button>
          <Button size="sm" variant="ghost" disabled={h.busy} onClick={() => void h.dismissNotice(n)}>
            Dismiss
          </Button>
        </div>
      </EditOnly>
    </section>
  );
}
