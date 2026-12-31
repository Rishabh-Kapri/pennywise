import { useId, useState } from 'react';
import { ArrowUUpLeft } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { formatCurrency } from '@/utils/format';
import { shortDay } from '@/utils/date.utils';
import type { ExpectedPayments, RefundNotice } from './useExpectedPayments';
import { WatchRow } from './WatchList';
import styles from './Owed.module.css';

/** A refund a shop wrote about: which payment it's for, and whether to expect it. */
export function RefundNoticeRow({ n, h }: { n: RefundNotice; h: ExpectedPayments }) {
  const canEdit = useCanEdit();
  const [picked, setPicked] = useState(n.likely);
  const group = useId();
  // With nothing to choose from there is nothing to ask.
  const purchase = n.purchases.length ? picked : '';
  return (
    <WatchRow
      icon={ArrowUUpLeft}
      label={`${n.party} says ${formatCurrency(n.amount)} is coming back`}
      title={`${n.party} says a refund is coming`}
      text={
        <>
          {formatCurrency(n.amount)}, from a message on {shortDay(n.receivedOn)}.
          {n.dueDate && ` Due by ${shortDay(n.dueDate)}.`}
          {n.reference && ` Ref ${n.reference}.`}
        </>
      }
      asks
      aside={
        canEdit && (
          <>
            <Button size="sm" variant="primary" disabled={h.busy || purchase === undefined} onClick={() => void h.acceptNotice(n, purchase ?? '')}>
              Expect it
            </Button>
            <Button size="sm" variant="secondary" disabled={h.busy} onClick={() => void h.dismissNotice(n)}>
              Dismiss
            </Button>
          </>
        )
      }
    >
      {canEdit &&
        (n.purchases.length > 0 ? (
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
        ))}
    </WatchRow>
  );
}
