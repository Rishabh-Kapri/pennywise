import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { refreshTransactionList } from '@/features/transactions/store/transactionSlice';
import { formatCurrency } from '@/utils/format';
import { ExpectedCard, ExpectedForm } from './ExpectedCard';
import { RefundNoticeCard } from './RefundNoticeCard';
import { LoadError, PageHead, PastList } from './OwedParts';
import { isOpen, totalOwed, useExpectedPayments } from './useExpectedPayments';
import styles from './Owed.module.css';

/** Settings → Money owed to me: refunds, reimbursements and money lent. */
export default function MoneyOwed() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(undefined, () => void dispatch(refreshTransactionList()));
  const [adding, setAdding] = useState(false);
  const open = h.list?.filter(isOpen) ?? [];
  const done = h.list?.filter((e) => !isOpen(e)) ?? [];
  return (
    <div className={styles.page}>
      <PageHead
        total={formatCurrency(totalOwed(open))}
        note="Not counted in your balances or Ready to Assign until it arrives."
        addLabel="Add"
        onAdd={!canEdit || adding ? undefined : () => setAdding(true)}
      />
      {canEdit && adding && (
        <section className={`${styles.section} ${styles.card}`} aria-label="Add money owed">
          <ExpectedForm busy={h.busy} onSave={h.create} onCancel={() => setAdding(false)} />
          <span className={styles.muted}>For a refund, open the purchase and choose “Expect money back”.</span>
        </section>
      )}
      <LoadError error={h.error} retry={h.retry} />
      {h.notices.map((n) => (
        <RefundNoticeCard key={n.id} n={n} h={h} />
      ))}
      {h.list && open.length === 0 && h.notices.length === 0 && !adding && <p className={styles.muted}>Nobody owes you anything right now.</p>}
      {open.map((e) => (
        <ExpectedCard key={e.id} e={e} h={h} />
      ))}
      <PastList items={done} word="finished" render={(e) => <ExpectedCard key={e.id} e={e} h={h} />} />
    </div>
  );
}
