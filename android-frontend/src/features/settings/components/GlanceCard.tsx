import { StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { Card } from '../../../components/Card';
import { AppText, Caption } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';

function StatCell({ label, value }: { label: string; value: number | string }) {
  return (
    <View style={styles.statCell}>
      <AppText variant="heading" tabular>{value}</AppText>
      <Caption>{label}</Caption>
    </View>
  );
}

/** How much the selected budget holds. */
export function GlanceCard() {
  const accountCount = useAppSelector((state) => state.accounts.allAccounts.length);
  const payeeCount = useAppSelector((state) => state.payees.allPayees.length);
  const tagCount = useAppSelector((state) => state.tags.tags.length);
  const transactionTotal = useAppSelector((state) => state.transactions.total);

  return (
    <Card style={styles.statsCard}>
      <StatCell label="Accounts" value={accountCount} />
      <View style={styles.statDivider} />
      <StatCell label="Payees" value={payeeCount} />
      <View style={styles.statDivider} />
      <StatCell label="Tags" value={tagCount} />
      <View style={styles.statDivider} />
      <StatCell label="Transactions" value={transactionTotal} />
    </Card>
  );
}

const styles = StyleSheet.create({
  statsCard: {
    flexDirection: 'row',
    alignItems: 'stretch',
    paddingVertical: spacing.md
  },
  statCell: {
    flex: 1,
    alignItems: 'center',
    gap: 2
  },
  statDivider: {
    width: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  }
});
