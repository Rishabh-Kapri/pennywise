import { useCallback, useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, ToastAndroid, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ErrorNote } from '../../../components/Form';
import { SheetOverlay } from '../../../components/Sheet';
import type { RootStackParamList } from '../../../navigation/types';
import { colors, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { formatCurrency, formatDayMonthYear } from '../../../utils/date';
import { errorMessage } from '../../../utils/errors';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../../category/store/categorySlice';
import { fetchAllLoanMetadata } from '../../loans/store/loanSlice';
import { fetchAllPayees } from '../../payees/store/payeeSlice';
import { fetchAllAccounts } from '../store/accountSlice';
import type { Account } from '../types';

type Use = {
  kind: string;
  count: number;
  items: { id: string; label: string; date?: string; amount?: number }[];
};
type Usage = {
  canDelete: boolean;
  inUse: Use[];
  removes: { openingBalance: number; loanDetails: boolean; statementPassword: boolean; payeeRules: number; assetValues: number };
};

const kinds: Record<string, { title: string; hint: string }> = {
  transactions: { title: 'Transactions', hint: 'Delete them or move them to another account.' },
  transfers: { title: 'Transfers from other accounts', hint: 'Delete them or choose another payee.' },
  recurring: { title: 'Recurring transactions', hint: 'Delete them, even if they are paused.' },
  statements: { title: 'Statements', hint: 'Delete them, or match them to another account.' },
  linkedLoans: { title: 'Linked loans', hint: 'They share an EMI with this loan, or did.' },
  goals: { title: 'Goals', hint: 'Delete them, or choose another loan to pay off.' }
};

/** Shows what uses an account, and deletes it once nothing does. The web's DeleteAccount. */
export function DeleteAccountOverlay({
  account,
  onBack,
  onClose,
  onDeleted
}: {
  account: Account;
  onBack: () => void;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const month = useAppSelector((state) => state.budgets.selectedMonth);
  const [usage, setUsage] = useState<Usage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);
  const id = account.id!;

  const load = useCallback(() => apiClient.get<Usage>(`accounts/${id}/usage`), [id]);
  useEffect(() => {
    let live = true;
    load()
      .then((found) => live && setUsage(found))
      .catch((err) => live && setError(errorMessage(err, 'Could not check what uses this account.')));
    return () => {
      live = false;
    };
  }, [load]);

  const view = (kind: string) => {
    onClose();
    if (kind === 'recurring') navigation.navigate('Recurring');
    else if (kind === 'statements') navigation.navigate('Reconcile', { accountId: id });
    else if (kind === 'linkedLoans') navigation.navigate('Loans');
    else if (kind === 'goals') navigation.navigate('Plan', { tab: 'goals' });
    else navigation.navigate('Main', { screen: 'Transactions', params: kind === 'transactions' ? { accountId: id } : undefined });
  };

  const remove = async () => {
    setDeleting(true);
    setError(null);
    try {
      await apiClient.delete(`accounts/${id}`);
    } catch (err) {
      setError(errorMessage(err, 'Could not delete the account.'));
      // Something may have started using it since; show what.
      await load().then(setUsage).catch(() => undefined);
      setDeleting(false);
      return;
    }
    ToastAndroid.show(`${account.name} deleted`, ToastAndroid.SHORT);
    onDeleted();
    dispatch(fetchAllAccounts());
    dispatch(fetchAllPayees());
    dispatch(fetchAllLoanMetadata());
    dispatch(fetchInflowAmount());
    if (month) dispatch(fetchAllCategoryGroups(month));
  };

  const removes = usage?.removes;
  const removed = removes
    ? [
        removes.openingBalance !== 0 &&
          `Its opening balance. Ready to Assign changes by ${removes.openingBalance < 0 ? '+' : ''}${formatCurrency(-removes.openingBalance)}.`,
        removes.loanDetails && 'Its loan details, rate and EMI history. Its budget category stays.',
        removes.assetValues > 0 && 'Its recorded values, which leave net worth and its history.',
        removes.statementPassword && 'Its saved statement password.',
        removes.payeeRules > 0 &&
          `${removes.payeeRules} payee ${removes.payeeRules === 1 ? 'rule' : 'rules'} that file transactions as a transfer to it.`
      ].filter((line): line is string => Boolean(line))
    : [];

  return (
    <SheetOverlay
      title={`Delete ${account.name}?`}
      onClose={() => !deleting && onBack()}
      size="tall"
      footer={
        <Button variant="danger" disabled={!usage?.canDelete || deleting} onPress={() => void remove()}>
          {deleting ? 'Deleting…' : 'Delete account'}
        </Button>
      }
    >
      <ScrollView contentContainerStyle={styles.body} showsVerticalScrollIndicator={false}>
        {!usage && !error ? <ActivityIndicator color={colors.primary} /> : null}
        {usage && !usage.canDelete ? (
          <>
            <AppText>
              {`This account can’t be deleted while it’s in use. Clear the items below first${
                account.closed ? '.' : ', or close the account to hide it and keep its history.'
              }`}
            </AppText>
            {usage.inUse.map((use) => (
              <View key={use.kind} style={styles.group}>
                <View style={styles.row}>
                  <AppText weight="medium" style={styles.grow}>
                    {`${kinds[use.kind]?.title ?? use.kind} · ${use.count}`}
                  </AppText>
                  <Pressable accessibilityRole="button" hitSlop={10} onPress={() => view(use.kind)}>
                    <AppText tone="primary">View</AppText>
                  </Pressable>
                </View>
                <AppText variant="caption" muted>
                  {kinds[use.kind]?.hint}
                </AppText>
                {use.items.map((item) => (
                  <View key={item.id} style={styles.row}>
                    <AppText numberOfLines={1} style={styles.grow}>
                      {item.label}
                    </AppText>
                    {item.date ? (
                      <AppText variant="caption" muted>
                        {formatDayMonthYear(item.date)}
                      </AppText>
                    ) : null}
                    {item.amount !== undefined ? <AppText tabular>{formatCurrency(item.amount)}</AppText> : null}
                  </View>
                ))}
                {use.count > use.items.length ? (
                  <AppText variant="caption" muted>
                    {`and ${use.count - use.items.length} more`}
                  </AppText>
                ) : null}
              </View>
            ))}
          </>
        ) : null}
        {usage?.canDelete ? (
          <>
            <AppText>Nothing uses this account. Deleting it can’t be undone.</AppText>
            {removed.length ? (
              <View style={styles.group}>
                <AppText weight="medium">Also removed</AppText>
                {removed.map((line) => (
                  <AppText key={line} muted>
                    {line}
                  </AppText>
                ))}
              </View>
            ) : null}
          </>
        ) : null}
        {error ? <ErrorNote>{error}</ErrorNote> : null}
      </ScrollView>
    </SheetOverlay>
  );
}

const styles = StyleSheet.create({
  body: { gap: spacing.lg, paddingBottom: spacing.lg },
  group: {
    gap: spacing.sm,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border,
    paddingTop: spacing.md
  },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  grow: { flex: 1, minWidth: 0 }
});
