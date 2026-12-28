import { formatSignedCurrency } from '@/utils/format';
import type { HistoryRow } from './HistoryTable';
import { categoryChanged, formatPercent, payeeChanged } from './predictions';
import styles from './HistoryDetails.module.css';

/** What was read from the email, why it was classified so, and what the user changed. */
export function HistoryDetails({ row }: { row: HistoryRow }) {
  return (
    <div className={styles.details}>
      {row.changed && (
        <div className={styles.block}>
          <h4>Your correction</h4>
          <dl className={styles.list}>
            {row.actualPayee && payeeChanged(row) && (
              <>
                <dt>Payee</dt>
                <dd>
                  <s>{row.payee ?? '—'}</s> → {row.actualPayee}
                </dd>
              </>
            )}
            {row.actualCategory && categoryChanged(row) && (
              <>
                <dt>Category</dt>
                <dd>
                  <s>{row.category ?? '—'}</s> → {row.actualCategory}
                </dd>
              </>
            )}
          </dl>
        </div>
      )}
      <div className={styles.block}>
        <h4>Read from the email</h4>
        <dl className={styles.list}>
          <dt>Account</dt>
          <dd>{row.extractedAccount || '—'}</dd>
          <dt>Payee</dt>
          <dd>{row.extractedPayee || '—'}</dd>
          <dt>Amount</dt>
          <dd>{row.amount != null ? formatSignedCurrency(row.amount) : '—'}</dd>
          <dt>Confidence</dt>
          <dd>
            payee {formatPercent(row.payeeConfidence)} · category {formatPercent(row.categoryConfidence)}
          </dd>
        </dl>
      </div>
      {row.llmReasoning && (
        <div className={`${styles.block} ${styles.wide}`}>
          <h4>AI reasoning</h4>
          <p className={styles.reasoning}>{row.llmReasoning}</p>
        </div>
      )}
      {!!row.metadata && (
        <details className={`${styles.block} ${styles.wide}`}>
          <summary>Raw metadata</summary>
          <pre className={styles.metadata}>{JSON.stringify(row.metadata, null, 2)}</pre>
        </details>
      )}
    </div>
  );
}
