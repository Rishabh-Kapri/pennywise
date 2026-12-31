import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { Button } from '@/components/common';
import { useAppDispatch } from '@/app/hooks';
import { refreshTransactionList } from '@/features/transactions/store/transactionSlice';
import { formatCurrency } from '@/utils/format';
import { ExpectedForm } from './ExpectedForm';
import { ExpectedRow } from './ExpectedRow';
import { netCost, useExpectedPayments } from './useExpectedPayments';
import { WatchList } from './WatchList';
import styles from './Owed.module.css';

/** In a transaction's details: money expected back for it, or what it settles. */
export function ExpectBack({ id, amount, payee }: { id: string; amount: number; payee: string }) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(id, () => void dispatch(refreshTransactionList()));
  const [adding, setAdding] = useState(false);
  const cost = -amount;
  const reserved = h.list?.reduce(
    (sum, e) => e.kind === 'refund' && e.status !== 'closed' && e.transaction?.id === id
      ? sum + Math.round(e.amount * 100)
      : sum,
    0,
  ) ?? 0;
  const refundLimit = Math.max(0, Math.round(cost * 100) - reserved) / 100;
  const net = netCost(cost, h.list ?? []);
  if ((!canEdit || cost <= 0) && !h.list?.length) return null;
  return (
    <section className={styles.section} aria-label="Money back">
      <div className={styles.row}>
        <span className={styles.muted}>{cost > 0 ? 'Money back' : 'Settles'}</span>
        {canEdit && cost > 0 && h.list && !adding && (
          <Button size="sm" variant="ghost" onClick={() => setAdding(true)}>
            Expect money back
          </Button>
        )}
      </div>
      {cost > 0 && net < cost && (
        <span>
          {formatCurrency(net)} after {formatCurrency(cost - net)} back
        </span>
      )}
      {canEdit && adding && (
        <ExpectedForm
          from={{ party: payee, amount: refundLimit }}
          transactionId={id}
          max={cost}
          refundLimit={refundLimit}
          busy={h.busy}
          onSave={h.create}
          onCancel={() => setAdding(false)}
        />
      )}
      {h.list && h.list.length > 0 && (
        <WatchList>
          {h.list.map((e) => (
            <ExpectedRow key={e.id} e={e} h={h} inTransaction={cost > 0} />
          ))}
        </WatchList>
      )}
      {h.error && (
        <span role="alert">
          {h.error}{' '}
          <Button size="sm" variant="ghost" onClick={h.retry}>
            Retry
          </Button>
        </span>
      )}
    </section>
  );
}
