import { useMemo, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ArrowRight, Check } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { LineChart, Segmented } from '../../../components/charts';
import { chartSeries, colors, radii, spacing } from '../../../theme';
import { formatDayMonth, formatSignedCurrency } from '../../../utils/date';
import type { Account } from '../../accounts/types';
import { RANGES, type Balance } from '../useBalance';
import { CardTitle } from './CardTitle';

const ACCOUNT_TYPE: Record<string, string> = {
  checking: 'Checking',
  savings: 'Savings',
  creditCard: 'Credit card',
  asset: 'Asset'
};

function AccountCheck({
  account,
  included,
  onToggle
}: {
  account: Account;
  included: boolean;
  onToggle: (accountId: string) => void;
}) {
  const accountBalance = account.balance ?? 0;
  return (
    <Pressable
      style={styles.accountRow}
      onPress={() => account.id && onToggle(account.id)}
      accessibilityRole="checkbox"
      accessibilityState={{ checked: included }}
    >
      <View style={[styles.check, included && styles.checkOn]}>
        {included ? <Check size={12} color={colors.onPrimary} /> : null}
      </View>
      <View style={layout.grow}>
        <AppText numberOfLines={1}>{account.name}</AppText>
        <AppText variant="caption" tone="faint">
          {ACCOUNT_TYPE[account.type] ?? 'Account'}
        </AppText>
      </View>
      <AppText weight="semibold" tabular tone={accountBalance < 0 ? 'danger' : undefined}>
        {formatSignedCurrency(accountBalance)}
      </AppText>
    </Pressable>
  );
}

export function BalanceTrendCard({ balance }: { balance: Balance }) {
  const { accounts, ids, history, range, setRange, toggle } = balance;
  const [showAccounts, setShowAccounts] = useState(false);
  const [selected, setSelected] = useState<number | null>(null);

  // a point per day is too fine for a phone-width line; sample down to ~45
  const points = useMemo(() => {
    const step = Math.max(1, Math.ceil(history.length / 45));
    return history
      .filter((_, i) => i % step === 0 || i === history.length - 1)
      .map((point) => ({ key: point.date, label: formatDayMonth(point.date), values: { balance: point.balance } }));
  }, [history]);
  const pick = selected != null ? points[selected] : null;

  return (
    <Card style={styles.card}>
      <CardTitle
        title="Balance trend"
        subtitle={pick ? `${pick.label} · ${formatSignedCurrency(pick.values.balance)}` : 'Tap the line for a day'}
        right={<Segmented options={RANGES} value={range} onChange={(value) => { setRange(value); setSelected(null); }} />}
      />
      <View style={styles.inset}>
        {points.length > 1 ? (
          <LineChart
            points={points}
            series={[{ key: 'balance', label: 'Balance', color: chartSeries[0] }]}
            height={140}
            selected={selected}
            onSelect={(index) => setSelected((current) => (current === index ? null : index))}
          />
        ) : (
          <AppText variant="caption" tone="faint">
            {ids.size === 0 ? 'Tick an account to chart its balance.' : 'Not enough history yet.'}
          </AppText>
        )}
      </View>

      <Pressable style={styles.linkRowBox} onPress={() => setShowAccounts((open) => !open)} accessibilityRole="button">
        <AppText weight="medium" style={layout.grow}>
          {showAccounts ? 'Hide accounts' : `Choose accounts · ${ids.size} of ${accounts.length}`}
        </AppText>
        <ArrowRight size={18} color={colors.text} style={showAccounts ? styles.rotateDown : undefined} />
      </Pressable>
      {showAccounts
        ? accounts.map((account) => (
            <AccountCheck
              key={account.id}
              account={account}
              included={Boolean(account.id && ids.has(account.id))}
              onToggle={toggle}
            />
          ))
        : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 10
  },
  // a grey panel inside a card (charts)
  inset: {
    gap: spacing.sm,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    padding: 10
  },
  linkRowBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.border,
    paddingHorizontal: spacing.md,
    paddingVertical: 10
  },
  rotateDown: {
    transform: [{ rotate: '90deg' }]
  },
  accountRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.xs
  },
  check: {
    width: 20,
    height: 20,
    borderRadius: 6,
    borderWidth: 1.5,
    borderColor: colors.faint,
    alignItems: 'center',
    justifyContent: 'center'
  },
  checkOn: {
    backgroundColor: colors.primary,
    borderColor: colors.primary
  }
});
