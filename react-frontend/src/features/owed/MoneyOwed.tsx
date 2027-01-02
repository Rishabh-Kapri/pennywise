import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { CheckCircle } from '@phosphor-icons/react';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useRef, useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { refreshTransactionList } from '@/features/transactions/store/transactionSlice';
import { formatCurrency } from '@/utils/format';
import { ExpectedForm } from './ExpectedForm';
import { ExpectedRow } from './ExpectedRow';
import { RefundNoticeRow } from './RefundNoticeRow';
import { LoadError, PageHead, PastList } from './OwedParts';
import { inPlace, isOpen } from './owedText';
import { totalOwed, useExpectedPayments, type ExpectedPayment } from './useExpectedPayments';
import { WatchList } from './WatchList';
import styles from './Owed.module.css';

/** Settings → Money owed to me: refunds, reimbursements and money lent. */
export default function MoneyOwed() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(undefined, () => void dispatch(refreshTransactionList()));
  const [adding, setAdding] = useState(false);
  const places = useRef(new Map<string, number>());
  // One just answered stays where it was, so it can be undone.
  const shown = (e: ExpectedPayment) => isOpen(e) || Boolean(h.answers[e.id]);
  const open = inPlace(places.current, h.list?.filter(shown) ?? []);
  const done = h.list?.filter((e) => !shown(e)) ?? [];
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
      {!h.error && h.list && open.length === 0 && h.notices.length === 0 && !adding && (
        <SettingsEmpty icon={CheckCircle} success title="Nobody owes you anything right now." />
      )}
      {(h.notices.length > 0 || open.length > 0) && (
        <WatchList>
          {h.notices.map((n) => (
            <RefundNoticeRow key={n.id} n={n} h={h} />
          ))}
          {open.map((e) => (
            <ExpectedRow key={e.id} e={e} h={h} />
          ))}
        </WatchList>
      )}
      <PastList
        items={done}
        word="finished"
        wrap={(rows) => <WatchList>{rows}</WatchList>}
        render={(e) => <ExpectedRow key={e.id} e={e} h={h} />}
      />
    </div>
  );
}
