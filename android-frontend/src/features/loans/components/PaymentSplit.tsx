import { useMonthPick } from '../../../components/useMonthPick';
import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { BarChart, Legend } from '../../../components/charts';
import { formatCurrency, formatMonthShort } from '../../../utils/date';
import { chartColors, colors, radii, spacing } from '../../../theme';
import type { LoanHistory } from '../types';
import { LoanFigure } from './LoanFigure';

export function PaymentSplit({ history }: { history: LoanHistory }) {
  const paid = history.months.filter((m) => m.payment > 0);
  const { selected, onSelect } = useMonthPick();
  if (!paid.length) return null;
  const principal = paid.reduce((sum, m) => sum + m.principal, 0);
  const interest = paid.reduce((sum, m) => sum + m.interest, 0);
  const pick = selected != null ? paid[selected] : null;

  return (
    <Card style={layout.gapMd}>
      <AppText variant="heading">Where each payment went</AppText>
      <Legend
        items={[
          { label: 'Principal', color: chartColors.principal, value: formatCurrency(principal) },
          { label: 'Interest', color: chartColors.interest, value: formatCurrency(interest) }
        ]}
      />
      <BarChart
        height={170}
        series={[
          { key: 'interest', label: 'Interest', color: chartColors.interest },
          { key: 'principal', label: 'Principal', color: chartColors.principal }
        ]}
        columns={paid.map((m) => ({
          key: m.month,
          label: formatMonthShort(m.month),
          values: { interest: m.interest, principal: m.principal }
        }))}
        selected={selected}
        onSelect={onSelect}
      />
      {pick ? (
        <View style={styles.detailBox}>
          <AppText variant="caption" weight="semibold">
            {formatMonthShort(pick.month)}
            {pick.assumed ? ' · scheduled, not recorded' : ''}
          </AppText>
          <LoanFigure sub label="Principal" value={formatCurrency(pick.principal)} />
          <LoanFigure sub label="Interest" value={formatCurrency(pick.interest)} />
          {pick.prepayment > 0 ? <LoanFigure sub label="Prepayment, included" value={formatCurrency(pick.prepayment)} /> : null}
          <LoanFigure sub label="Balance after" value={formatCurrency(pick.balance)} />
        </View>
      ) : (
        <AppText variant="caption" tone="faint">
          Tap a month for its split.
          {paid.some((m) => m.assumed) ? ' Months before your first recorded payment assume the scheduled one.' : ''}
        </AppText>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  detailBox: {
    gap: spacing.xs,
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.md,
    padding: spacing.md
  }
});
