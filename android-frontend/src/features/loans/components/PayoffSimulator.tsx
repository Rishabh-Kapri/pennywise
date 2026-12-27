import { layout } from '../../../components/layout';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { Rocket } from 'lucide-react-native';
import { AmountSheet } from '../../../components/AmountKeypad';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { formatCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import type { LoanMetadata } from '../types';
import { formatPayoffDuration, projectPayoff } from '../utils/payoffCalculator';
import { monthsFromNow } from '../utils/monthsFromNow';

export function PayoffSimulator({ balance, loan }: { balance: number; loan: LoanMetadata }) {
  const [extra, setExtra] = useState(0);
  const [lumpSum, setLumpSum] = useState(0);
  const [editing, setEditing] = useState<'extra' | 'lump' | null>(null);
  const base = projectPayoff({ currentBalance: balance, interestRate: loan.interestRate, monthlyPayment: loan.monthlyPayment });
  const target = projectPayoff({
    currentBalance: balance,
    interestRate: loan.interestRate,
    monthlyPayment: loan.monthlyPayment,
    extraMonthlyPayment: extra,
    oneTimeExtraPayment: lumpSum
  });
  const changed = extra > 0 || lumpSum > 0;

  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <Rocket size={18} color={colors.primary} />
        <AppText variant="heading">Pay it off faster</AppText>
      </View>
      <View style={layout.columns}>
        <Pressable style={styles.inputTile} onPress={() => setEditing('extra')}>
          <Caption>Extra every month</Caption>
          <AppText weight="semibold" tabular>
            {extra ? formatCurrency(extra) : 'Add'}
          </AppText>
        </Pressable>
        <Pressable style={styles.inputTile} onPress={() => setEditing('lump')}>
          <Caption>One-time payment now</Caption>
          <AppText weight="semibold" tabular>
            {lumpSum ? formatCurrency(lumpSum) : 'Add'}
          </AppText>
        </Pressable>
      </View>
      {changed ? (
        target.paysOff ? (
          <View style={styles.savings}>
            <View style={styles.savingCell}>
              <Caption>Interest saved</Caption>
              <AppText variant="heading" tone="success" tabular>
                {formatCurrency(base.totalInterest - target.totalInterest)}
              </AppText>
            </View>
            <View style={styles.savingCell}>
              <Caption>Debt-free sooner by</Caption>
              <AppText variant="heading" tone="success">
                {formatPayoffDuration(base.months - target.months)}
              </AppText>
            </View>
            <AppText variant="caption" tone="faint" style={styles.fullWidth}>
              Paid off {monthsFromNow(target.months) ?? '—'} instead of {monthsFromNow(base.months) ?? '—'}.
            </AppText>
          </View>
        ) : (
          <AppText variant="caption" tone="danger">
            That payment doesn't cover the interest.
          </AppText>
        )
      ) : (
        <AppText variant="caption" tone="faint">
          Try an extra amount to see the interest and time it saves.
        </AppText>
      )}
      <AmountSheet
        visible={editing !== null}
        title={editing === 'lump' ? 'One-time payment' : 'Extra each month'}
        initialValue={editing === 'lump' ? lumpSum : extra}
        onClose={() => setEditing(null)}
        onSave={(value) => {
          if (editing === 'lump') setLumpSum(Math.max(value, 0));
          else setExtra(Math.max(value, 0));
          setEditing(null);
        }}
      />
    </Card>
  );
}

const styles = StyleSheet.create({
  inputTile: {
    flex: 1,
    gap: 2,
    backgroundColor: colors.surfaceStrong,
    borderRadius: radii.md,
    padding: spacing.md
  },
  savings: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.md
  },
  savingCell: {
    flex: 1,
    gap: 2
  },
  fullWidth: {
    width: '100%'
  }
});
