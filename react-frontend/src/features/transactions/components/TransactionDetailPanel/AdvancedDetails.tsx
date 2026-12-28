import type { ReactNode } from 'react';
import { CaretRightIcon } from '@phosphor-icons/react';
import { useTransactionPart } from '../../hooks/useTransactionPart';
import type { Transaction, TransactionPredictionDetails } from '../../types/transaction.types';
import parts from './PanelParts.module.css';
import { CipherPredictionDetails, LegacyPredictionDetails } from './PredictionDetails';
import styles from './AdvancedDetails.module.css';

function Prediction({ transactionId }: { transactionId?: string }) {
  const {
    data: details,
    isLoading,
    error,
  } = useTransactionPart<TransactionPredictionDetails>(
    transactionId && `predictions/transactions/${transactionId}`,
    'Failed to load prediction',
  );

  if (isLoading) return <span className={parts.emptyValue}>Loading prediction...</span>;
  if (error) return <span className={parts.errorText}>{error}</span>;
  if (details?.cipherPrediction) return <CipherPredictionDetails prediction={details.cipherPrediction} />;
  if (details?.prediction) return <LegacyPredictionDetails prediction={details.prediction} />;
  return <span className={parts.emptyValue}>No prediction found for this transaction.</span>;
}

/** What the pipeline read and predicted, folded away. `sources` is the list of bank messages. */
export function AdvancedDetails({ txn, sources }: { txn: Transaction; sources: ReactNode }) {
  return (
    <details className={styles.section}>
      <summary className={styles.summary}>
        <CaretRightIcon size={13} weight="bold" className={styles.caret} />
        <span>Prediction &amp; source</span>
      </summary>

      <div className={styles.content}>
        <section className={parts.group}>
          <span className={parts.sectionTitle}>Sources</span>
          {sources}
        </section>

        <section className={parts.group}>
          <span className={parts.sectionTitle}>Prediction</span>
          <Prediction transactionId={txn.id} />
        </section>

        {txn.summary && (
          <section className={parts.group}>
            <span className={parts.sectionTitle}>Summary</span>
            <pre className={parts.rawTextBlock}>{txn.summary}</pre>
          </section>
        )}
      </div>
    </details>
  );
}
