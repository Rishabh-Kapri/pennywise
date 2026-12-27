import type { Transaction } from '@/features/transactions/types/transaction.types';
import { formatCurrency } from '@/utils/format';
import parts from './LoanParts.module.css';
import styles from './LoanActivity.module.css';

interface Props {
  transactions: Transaction[];
  /** Category names by transaction id, for payments whose other side carries the category. */
  categoryMap: Record<string, string>;
}

export function LoanActivity({ transactions, categoryMap }: Props) {
  if (transactions.length === 0) {
    return (
      <div className={styles.section}>
        <div className={parts.emptyState}>
          <p>No transactions recorded for this loan account yet.</p>
        </div>
      </div>
    );
  }

  return (
    <div className={styles.section}>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Date</th>
            <th>Payee</th>
            <th>Category</th>
            <th className={styles.amount}>Amount</th>
          </tr>
        </thead>
        <tbody>
          {transactions.map((txn) => (
            <tr key={txn.id}>
              <td>
                {new Date(txn.date).toLocaleDateString('en-IN', {
                  day: 'numeric',
                  month: 'short',
                  year: 'numeric',
                })}
              </td>
              <td>{txn.payeeName || '—'}</td>
              <td>{txn.categoryName || categoryMap[txn.transferTransactionId ?? ''] || '—'}</td>
              <td
                className={`${styles.amount} ${(txn.inflow ?? 0) > 0 ? styles.positive : styles.negative}`}
              >
                {formatCurrency(txn.inflow ?? txn.outflow ?? 0)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
