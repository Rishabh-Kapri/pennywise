import { StyleSheet, View } from 'react-native';
import { ArrowDown, ArrowUp, ArrowUpRight } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { CircleButton } from '../../../components/Blocks';
import { HatchMeter } from '../../../components/Hatch';
import { colors, radii, spacing } from '../../../theme';
import {
  formatCompactCurrency,
  formatCurrency,
  formatMonthName,
  formatSignedCurrency,
  shiftMonth
} from '../../../utils/date';
import { selectMonthCashFlow } from '../store/dashboardSlice';

function Change({ current, previous, upIsGood, against }: { current: number; previous: number | null; upIsGood: boolean; against: string }) {
  if (previous === null) return null;
  const diff = current - previous;
  if (Math.round(diff) === 0) {
    return (
      <AppText variant="caption" tone="faint">
        Same as {against}
      </AppText>
    );
  }
  const up = diff > 0;
  const good = up === upIsGood;
  return (
    <View style={layout.rowXs}>
      {up ? <ArrowUp size={12} color={good ? colors.success : colors.danger} /> : <ArrowDown size={12} color={good ? colors.success : colors.danger} />}
      <AppText variant="caption" weight="semibold" tone={good ? 'success' : 'danger'}>
        {formatCompactCurrency(Math.abs(diff))}
      </AppText>
      <AppText variant="caption" tone="faint">
        {' '}
        vs {against}
      </AppText>
    </View>
  );
}

export function ThisMonthCard({ onReports }: { onReports: () => void }) {
  const flow = useAppSelector(selectMonthCashFlow);
  if (!flow) return null;
  const prevName = formatMonthName(shiftMonth(flow.month, -1), 'short');
  const spentShare = flow.income > 0 ? flow.spending / flow.income : null;
  const aboveIncome = flow.net < 0;

  return (
    <Card style={styles.card}>
      <View style={layout.rowMd}>
        <View style={layout.grow}>
          <Caption>Spent in {formatMonthName(flow.month)}</Caption>
          <AppText variant="title" tabular numberOfLines={1} adjustsFontSizeToFit>
            {formatCurrency(flow.spending)}
          </AppText>
          <Change current={flow.spending} previous={flow.prevSpending} upIsGood={false} against={prevName} />
        </View>
        <CircleButton label="Open reports" onPress={onReports}>
          <ArrowUpRight size={18} color={colors.text} />
        </CircleButton>
      </View>

      <View style={layout.columns}>
        <View style={styles.statTile}>
          <Caption>Income</Caption>
          <AppText weight="bold" tabular tone="success" numberOfLines={1} adjustsFontSizeToFit style={styles.statValue}>
            {formatSignedCurrency(flow.income, true)}
          </AppText>
          <Change current={flow.income} previous={flow.prevIncome} upIsGood against={prevName} />
        </View>
        <View style={styles.statTile}>
          <Caption>{aboveIncome ? 'Above income' : 'Income after spending'}</Caption>
          <AppText weight="bold" tabular tone={aboveIncome ? 'danger' : 'default'} numberOfLines={1} adjustsFontSizeToFit style={styles.statValue}>
            {formatCurrency(Math.abs(flow.net))}
          </AppText>
          <AppText variant="caption" tone="faint">
            {spentShare === null ? 'No income yet' : `${Math.round(spentShare * 100)}% of income spent`}
          </AppText>
        </View>
      </View>

      <View style={styles.box}>
        <HatchMeter percent={spentShare === null ? 0 : spentShare * 100} />
        <View style={layout.rowMd}>
          <Caption style={layout.grow}>Of income</Caption>
          <Caption tabular>
            <AppText variant="caption" weight="semibold">
              {formatCurrency(flow.spending)}
            </AppText>
            {` / ${formatCurrency(flow.income)}`}
          </Caption>
        </View>
      </View>

      {flow.avgMonths > 0 ? (
        <AppText variant="caption" tone="faint">
          {`Monthly average, last ${flow.avgMonths === 1 ? 'month' : `${flow.avgMonths} months`}: +${formatCurrency(flow.avgIncome)} in · −${formatCurrency(flow.avgSpending)} out`}
        </AppText>
      ) : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 10
  },
  // a bordered panel inside a card
  box: {
    gap: spacing.sm,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.border,
    padding: 10
  },
  statTile: {
    flex: 1,
    alignItems: 'center',
    gap: 2,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.border,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.sm
  },
  statValue: {
    fontSize: 17
  }
});
