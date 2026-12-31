import { spendingProgress } from '../spendingProgress';
import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { PillBars } from '../../../components/Blocks';
import { Card } from '../../../components/Card';
import { ProgressBar } from '../../../components/ProgressBar';
import { colors } from '../../../theme';
import { formatCurrency } from '../../../utils/date';

export function SpendingCard({
  spent,
  available,
  color,
  history
}: {
  spent: number;
  available: number;
  color: string;
  history: { month: string; value: number }[];
}) {
  const { over, percent, funds } = spendingProgress(spent, available);
  return (
    <Card style={styles.card}>
      <View style={layout.rowSm}>
        <AppText variant="heading" tabular style={layout.grow}>
          {formatCurrency(spent)}
        </AppText>
        <AppText tone="faint" tabular>
          {funds > 0 ? `of ${formatCurrency(funds)}` : 'Spent'}
        </AppText>
      </View>
      <ProgressBar percent={percent} height={6} color={over ? colors.danger : color} />
      <View style={layout.rowSm}>
        <AppText variant="caption" tone={over ? 'danger' : 'muted'} style={layout.grow}>
          {over ? `Overspent by ${formatCurrency(-available)}` : `${formatCurrency(available)} available`}
        </AppText>
        {!over && funds > 0 ? (
          <AppText variant="caption" weight="bold" tabular>
            {`${Math.round(percent)}%`}
          </AppText>
        ) : null}
      </View>
      <PillBars title="Spending analytics" points={history} />
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 10
  }
});
