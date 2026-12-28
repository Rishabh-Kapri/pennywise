import { useAppSelector } from '@/app/hooks';
import { confidenceLevel, confidencePercent, formatAmount, formatConfidence } from '@/utils/format';
import type { CipherPrediction, TransactionPrediction } from '../../types/transaction.types';
import { Fact } from './Fact';
import parts from './PanelParts.module.css';
import styles from './PredictionDetails.module.css';

function formatOptionalAmount(value?: number | null) {
  if (value === null || value === undefined) return '-';
  const sign = value >= 0 ? '+' : '-';
  return `${sign}${formatAmount(Math.abs(value))}`;
}

function PredictionMetric({
  label,
  value,
  confidence,
}: {
  label: string;
  value?: string | null;
  confidence?: number | null;
}) {
  const percent = confidence == null ? 0 : confidencePercent(confidence);
  const tone = { high: styles.confidenceHigh, medium: styles.confidenceMid, low: styles.confidenceLow, unknown: '' }[
    confidenceLevel(confidence)
  ];
  return (
    <div className={`${styles.metric} ${tone}`}>
      <span className={styles.label}>{label}</span>
      <strong className={styles.value}>{value || '-'}</strong>
      <span className={styles.confidence}>{formatConfidence(confidence)}</span>
      <span className={styles.meter} aria-hidden="true">
        <span style={{ width: `${percent}%` }} />
      </span>
    </div>
  );
}

export function CipherPredictionDetails({ prediction }: { prediction: CipherPrediction }) {
  const payees = useAppSelector((state) => state.payees.allPayees);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const predictedPayee = payees.find((payee) => payee.id === prediction.predictedPayeeId);
  const predictedCategory = categories.find((category) => category.id === prediction.predictedCategoryId);

  return (
    <div className={parts.group}>
      <div className={styles.grid}>
        <PredictionMetric
          label="Account"
          value={prediction.extractedAccount}
          confidence={prediction.accountConfidence}
        />
        <PredictionMetric
          label="Payee"
          value={predictedPayee?.name || prediction.extractedPayee}
          confidence={prediction.payeeConfidence}
        />
        <PredictionMetric label="Category" value={predictedCategory?.name} confidence={prediction.categoryConfidence} />
      </div>
      <dl className={parts.facts}>
        <Fact label="Predicted amount">{formatOptionalAmount(prediction.amount)}</Fact>
        <Fact label="Source">{prediction.source || '-'}</Fact>
        <Fact label="User corrected">{prediction.hasUserCorrected ? 'Yes' : 'No'}</Fact>
      </dl>
      {prediction.llmReasoning && <pre className={parts.rawTextBlock}>{prediction.llmReasoning}</pre>}
    </div>
  );
}

export function LegacyPredictionDetails({ prediction }: { prediction: TransactionPrediction }) {
  return (
    <div className={parts.group}>
      <div className={styles.grid}>
        <PredictionMetric label="Account" value={prediction.account} confidence={prediction.accountPrediction} />
        <PredictionMetric label="Payee" value={prediction.payee} confidence={prediction.payeePrediction} />
        <PredictionMetric label="Category" value={prediction.category} confidence={prediction.categoryPrediction} />
      </div>
      <dl className={parts.facts}>
        <Fact label="Predicted amount">{formatOptionalAmount(prediction.amount)}</Fact>
        <Fact label="User corrected">{prediction.hasUserCorrected ? 'Yes' : 'No'}</Fact>
        <Fact label="Corrected account">{prediction.userCorrectedAccount || '-'}</Fact>
        <Fact label="Corrected payee">{prediction.userCorrectedPayee || '-'}</Fact>
        <Fact label="Corrected category">{prediction.userCorrectedCategory || '-'}</Fact>
      </dl>
      {prediction.emailText && <pre className={parts.rawTextBlock}>{prediction.emailText}</pre>}
    </div>
  );
}
