import { CheckCircle } from '@phosphor-icons/react';
import type { CipherPrediction } from '@/features/transactions/types/transaction.types';
import { formatCount } from '@/utils/format';
import { categoryChanged, formatPercent, payeeChanged } from './predictions';
import { SettingsCard } from './SettingsCard';
import { SourceBreakdown } from './SourceBreakdown';
import card from './SettingsCard.module.css';
import styles from './PerformanceCard.module.css';

const MONTH_MS = 30 * 24 * 60 * 60 * 1000;

function averageConfidence(predictions: CipherPrediction[]): number | null {
  const values = predictions.flatMap((p) =>
    [p.payeeConfidence, p.categoryConfidence].filter((v): v is number => v != null),
  );
  return values.length ? values.reduce((sum, v) => sum + v, 0) / values.length : null;
}

function StatTile({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className={styles.statTile}>
      <span className={styles.statLabel}>{label}</span>
      <span className={styles.statValue}>{value}</span>
      {sub && <span className={styles.statSub}>{sub}</span>}
    </div>
  );
}

export function PerformanceCard({ predictions }: { predictions: CipherPrediction[] }) {
  const total = predictions.length;
  const payeeFixes = predictions.filter(payeeChanged).length;
  const categoryFixes = predictions.filter(categoryChanged).length;
  const changed = predictions.filter((p) => payeeChanged(p) || categoryChanged(p)).length;
  const avgConfidence = averageConfidence(predictions);
  const recent = predictions.filter(
    (p) => p.createdAt && Date.now() - new Date(p.createdAt).getTime() <= MONTH_MS,
  ).length;

  return (
    <SettingsCard
      icon={<CheckCircle size={18} weight="duotone" />}
      title="Prediction performance"
      description="How often Pennywise picks the right payee and category for imported transactions."
    >
      {total === 0 ? (
        <p className={card.text}>
          No predictions yet. They appear once bank emails start turning into transactions.
        </p>
      ) : (
        <>
          <div className={styles.statGrid}>
            <StatTile
              label="Predictions"
              value={formatCount(total)}
              sub={`${formatCount(recent)} in the last 30 days`}
            />
            <StatTile
              label="Kept as predicted"
              value={formatPercent((total - changed) / total)}
              sub={`${formatCount(total - changed)} of ${formatCount(total)}`}
            />
            <StatTile
              label="Corrected"
              value={formatCount(changed)}
              sub={`${formatCount(payeeFixes)} payee · ${formatCount(categoryFixes)} category`}
            />
            <StatTile label="Avg confidence" value={formatPercent(avgConfidence)} sub="Payee and category" />
          </div>
          <SourceBreakdown predictions={predictions} />
        </>
      )}
    </SettingsCard>
  );
}
