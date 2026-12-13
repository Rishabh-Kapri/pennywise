import { useMemo, useState } from 'react';
import { Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { ChevronDown, ChevronRight, Plus, WalletCards } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import type { RootStackParamList } from '../../../navigation/types';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency, formatDayMonth } from '../../../utils/date';
import { AccountForm } from '../components/AccountForm';
import { BankBadge } from '../components/BankBadge';
import { CardWalletRow, useCardDueDates } from '../components/CardWallet';
import { fetchAllAccounts } from '../store/accountSlice';
import {
  BudgetAccountType,
  LoanAccountNames,
  TrackingAccountNames,
  accountTypeName,
  type Account
} from '../types';

type Group = { key: string; name: string; accounts: Account[] };

function AccountRow({ account, due, onPress }: { account: Account; due?: string; onPress: () => void }) {
  const balance = account.balance ?? 0;
  const detail = [
    accountTypeName(account.type),
    account.suffix ? `••${account.suffix}` : '',
    due ? `Due ${formatDayMonth(due)}` : '',
    account.closed ? 'Closed' : ''
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${account.name}, ${formatCurrency(balance)}`}
      android_ripple={{ color: colors.surfaceStrong }}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
      onPress={onPress}
    >
      <BankBadge name={account.name} bank={account.bank} type={account.type} size={38} />
      <View style={styles.rowText}>
        <AppText weight="medium" numberOfLines={1}>
          {account.name}
        </AppText>
        <AppText variant="caption" muted numberOfLines={1}>
          {detail}
        </AppText>
      </View>
      <AppText weight="semibold" tabular tone={balance < 0 ? 'danger' : undefined}>
        {formatCurrency(balance)}
      </AppText>
    </Pressable>
  );
}

/**
 * Every account of the budget, credit cards first: the web's Accounts page.
 * Tapping one opens its page; New adds an account.
 */
export function AccountsScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const all = useAppSelector((state) => state.accounts.allAccounts);
  const loading = useAppSelector((state) => state.accounts.loading);
  const [creating, setCreating] = useState(false);
  const [showClosed, setShowClosed] = useState(false);

  const accounts = useMemo(() => all.filter((account) => account.id && !account.deleted), [all]);
  const cardIds = useMemo(
    () =>
      accounts
        .filter((account) => account.type === BudgetAccountType.CREDIT_CARD && !account.closed)
        .map((account) => account.id as string),
    [accounts]
  );
  const dueDates = useCardDueDates(cardIds);

  const groups: Group[] = useMemo(() => {
    const open = accounts.filter((account) => !account.closed);
    const of = (types: readonly string[]) => open.filter((account) => types.includes(account.type));
    return [
      { key: 'cards', name: 'Credit cards', accounts: of([BudgetAccountType.CREDIT_CARD]) },
      { key: 'bank', name: 'Bank accounts', accounts: of([BudgetAccountType.CHECKING, BudgetAccountType.SAVINGS]) },
      { key: 'tracking', name: 'Tracking', accounts: of(TrackingAccountNames.map((item) => item.value)) },
      { key: 'loans', name: 'Loans', accounts: of(LoanAccountNames.map((item) => item.value)) }
    ].filter((group) => group.accounts.length > 0);
  }, [accounts]);
  const closed = accounts.filter((account) => account.closed);

  const totals = useMemo(
    () =>
      accounts.reduce(
        (sum, account) => {
          const balance = account.balance ?? 0;
          return {
            assets: sum.assets + Math.max(balance, 0),
            debts: sum.debts + Math.min(balance, 0),
            net: sum.net + balance
          };
        },
        { assets: 0, debts: 0, net: 0 }
      ),
    [accounts]
  );

  const open = (account: Account) => account.id && navigation.navigate('Account', { id: account.id });

  return (
    <Screen
      refreshControl={
        <RefreshControl refreshing={loading === 'pending'} onRefresh={() => dispatch(fetchAllAccounts())} tintColor={colors.primary} />
      }
    >
      <StackHeader
        title="Accounts"
        subtitle={`${accounts.length - closed.length} open${closed.length ? ` · ${closed.length} closed` : ''}`}
        right={
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="New account"
            style={({ pressed }) => [styles.addButton, pressed && styles.pressed]}
            onPress={() => setCreating(true)}
          >
            <Plus size={18} color={colors.onPrimary} />
          </Pressable>
        }
      />

      {accounts.length ? (
        <>
          <View style={styles.stats}>
            {[
              { label: 'Net worth', value: totals.net },
              { label: 'Assets', value: totals.assets },
              { label: 'Debts', value: totals.debts }
            ].map((stat) => (
              <View key={stat.label} style={styles.stat}>
                <AppText variant="caption" muted>
                  {stat.label}
                </AppText>
                <AppText weight="bold" tabular numberOfLines={1} adjustsFontSizeToFit tone={stat.value < 0 ? 'danger' : undefined}>
                  {formatCurrency(stat.value)}
                </AppText>
              </View>
            ))}
          </View>

          <CardWalletRow title="Credit cards" onOpen={(id) => navigation.navigate('Account', { id })} />

          {groups.map((group) => {
            const total = group.accounts.reduce((sum, account) => sum + (account.balance ?? 0), 0);
            return (
              <View key={group.key} style={styles.group}>
                <View style={styles.groupHead}>
                  <AppText variant="label" tone="faint" style={styles.grow}>
                    {`${group.name} · ${group.accounts.length}`}
                  </AppText>
                  <AppText variant="caption" tone={total < 0 ? 'danger' : 'faint'} tabular>
                    {formatCurrency(total)}
                  </AppText>
                </View>
                <View style={styles.card}>
                  {group.accounts.map((account, index) => (
                    <View key={account.id}>
                      {index ? <View style={styles.divider} /> : null}
                      <AccountRow account={account} due={dueDates[account.id as string]} onPress={() => open(account)} />
                    </View>
                  ))}
                </View>
              </View>
            );
          })}

          {closed.length ? (
            <View style={styles.group}>
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ expanded: showClosed }}
                style={styles.groupHead}
                onPress={() => setShowClosed((value) => !value)}
              >
                <AppText variant="label" tone="faint" style={styles.grow}>
                  {`Closed · ${closed.length}`}
                </AppText>
                {showClosed ? <ChevronDown size={16} color={colors.faint} /> : <ChevronRight size={16} color={colors.faint} />}
              </Pressable>
              {showClosed ? (
                <View style={styles.card}>
                  {closed.map((account, index) => (
                    <View key={account.id}>
                      {index ? <View style={styles.divider} /> : null}
                      <AccountRow account={account} onPress={() => open(account)} />
                    </View>
                  ))}
                </View>
              ) : null}
            </View>
          ) : null}
        </>
      ) : (
        <EmptyState
          icon={<WalletCards size={26} color={colors.primary} />}
          title={loading === 'pending' ? 'Loading accounts' : 'No accounts yet'}
          body="Add your bank accounts and credit cards to track their balances and statements."
        />
      )}

      {creating ? (
        <AccountForm
          onClose={() => setCreating(false)}
          onSaved={(account) => account.id && navigation.navigate('Account', { id: account.id })}
        />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  addButton: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primary
  },
  pressed: {
    opacity: 0.75
  },
  stats: {
    flexDirection: 'row',
    gap: spacing.sm
  },
  stat: {
    flex: 1,
    minWidth: 0,
    gap: 2,
    borderRadius: radii.md,
    backgroundColor: colors.surface,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm + 2
  },
  group: {
    gap: spacing.sm
  },
  groupHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingHorizontal: spacing.xs
  },
  grow: {
    flex: 1
  },
  card: {
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    overflow: 'hidden'
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.md,
    paddingVertical: 10
  },
  rowText: {
    flex: 1,
    minWidth: 0,
    gap: 1
  },
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border,
    marginLeft: spacing.md + 38 + spacing.md
  }
});
