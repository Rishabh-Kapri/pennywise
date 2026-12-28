import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { Ring } from '../../../components/charts';
import { formatCurrency } from '../../../utils/date';
import { colors, spacing } from '../../../theme';
import type { LoanProgress } from '../useLoanProgress';
import { monthsFromNow } from '../utils/monthsFromNow';
import { LoanFigure } from './LoanFigure';

export function LoanSummary({
  progress,
  closed,
  historyFailed
}: {
  progress: LoanProgress;
  closed: boolean;
  historyFailed: boolean;
}) {
  return (
    <>
      <Card style={styles.heroCard}>
        <Ring percent={progress.percentPaid} size={112} stroke={10} color={colors.success}>
          <AppText variant="heading" tabular>
            {progress.percentPaid}%
          </AppText>
          <AppText variant="caption" tone="faint">
            repaid
          </AppText>
        </Ring>
        <View style={styles.heroText}>
          <Caption>Principal outstanding</Caption>
          <AppText variant="title" tabular>
            {formatCurrency(progress.currentBalance)}
          </AppText>
          <AppText variant="caption" tone="faint">
            {closed ? 'Settled' : `Debt-free ${monthsFromNow(progress.projection.months) ?? 'never at this payment'}`}
          </AppText>
        </View>
      </Card>

      <Card style={layout.gapMd}>
        <LoanFigure label="Paid so far" value={formatCurrency(progress.principalPaid + progress.interestPaid)} />
        <LoanFigure sub label="Principal" value={formatCurrency(progress.principalPaid)} tone="success" />
        <LoanFigure sub label="Interest" value={formatCurrency(progress.interestPaid)} />
        <View style={styles.divider} />
        <LoanFigure
          label="Interest still to pay"
          value={Number.isFinite(progress.projection.totalInterest) ? formatCurrency(progress.projection.totalInterest) : '—'}
        />
        <LoanFigure
          label="Total interest over the loan"
          value={
            Number.isFinite(progress.projection.totalInterest)
              ? formatCurrency(progress.interestPaid + progress.projection.totalInterest)
              : '—'
          }
        />
        {!progress.exact ? (
          <AppText variant="caption" tone="faint">
            {historyFailed
              ? "Couldn't load the payment history, so every payment is counted as principal for now."
              : 'Loading the payment history…'}
          </AppText>
        ) : null}
      </Card>
    </>
  );
}

const styles = StyleSheet.create({
  heroCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xl
  },
  heroText: {
    flex: 1,
    gap: 2
  },
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  }
});
