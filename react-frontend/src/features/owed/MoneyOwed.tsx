import { useState } from 'react';
import { Button } from '@/components/common';
import { useAppDispatch } from '@/app/hooks';
import { fetchAllTransaction } from '@/features/transactions/store/transactionSlice';
import { formatCurrency } from '@/utils/format';
import { ExpectedCard, ExpectedForm } from './ExpectedCard';
import { RefundNoticeCard } from './RefundNoticeCard';
import { isOpen, totalOwed, useExpectedPayments } from './useExpectedPayments';
import styles from './Owed.module.css';

/** Settings → Money owed to me: refunds, reimbursements and money lent. */
export default function MoneyOwed() {
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(undefined, () => void dispatch(fetchAllTransaction({})));
  const [adding, setAdding] = useState(false);
  const [past, setPast] = useState(false);
  const open = h.list?.filter(isOpen) ?? [];
  const done = h.list?.filter((e) => !isOpen(e)) ?? [];
  return (
    <div className={styles.page}>
      <div className={styles.row}>
        <div>
          <div className={styles.total}>{formatCurrency(totalOwed(open))}</div>
          <div className={styles.muted}>Not counted in your balances or Ready to Assign until it arrives.</div>
        </div>
        {!adding && (
          <Button size="sm" onClick={() => setAdding(true)}>
            Add
          </Button>
        )}
      </div>
      {adding && (
        <section className={`${styles.section} ${styles.card}`} aria-label="Add money owed">
          <ExpectedForm busy={h.busy} onSave={h.create} onCancel={() => setAdding(false)} />
          <span className={styles.muted}>For a refund, open the purchase and choose “Expect money back”.</span>
        </section>
      )}
      {h.error && (
        <div role="alert" className={styles.row}>
          {h.error}
          <Button size="sm" variant="ghost" onClick={h.retry}>
            Retry
          </Button>
        </div>
      )}
      {h.notices.map((n) => (
        <RefundNoticeCard key={n.id} n={n} h={h} />
      ))}
      {h.list && open.length === 0 && h.notices.length === 0 && !adding && <p className={styles.muted}>Nobody owes you anything right now.</p>}
      {open.map((e) => (
        <ExpectedCard key={e.id} e={e} h={h} />
      ))}
      {done.length > 0 && (
        <Button size="sm" variant="ghost" aria-expanded={past} onClick={() => setPast(!past)}>
          {past ? 'Hide finished' : `Show ${done.length} finished`}
        </Button>
      )}
      {past && done.map((e) => <ExpectedCard key={e.id} e={e} h={h} />)}
    </div>
  );
}
