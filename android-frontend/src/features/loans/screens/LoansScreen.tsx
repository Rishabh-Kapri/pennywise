import { EditOnly } from '../../sharing/EditOnly';
import { useLoanLinks } from '../useLoanLinks';
import { layout } from '../../../components/layout';
import { LinkedLoans } from '../components/LinkedLoans';
import { LoanReviews } from '../components/LoanReviews';
import { SettleLoan, SettlementDetails } from '../components/Settlement';
import { Prepayments } from '../components/Prepayments';
import { LoanBalanceChecks, LoanTerms } from '../components/LoanTerms';
import { useMemo, useState } from 'react';
import { Pressable, RefreshControl, ScrollView, StyleSheet, View } from 'react-native';
import { Landmark, Pencil } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText, Caption } from '../../../components/AppText';
import { PillButton } from '../../../components/Form';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { formatCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import { fetchAllAccounts, selectSettledLoans } from '../../accounts/store/accountSlice';
import { fetchAllLoanMetadata } from '../store/loanSlice';
import { useLoanHistory } from '../useLoanHistory';
import { useLoanProgress } from '../useLoanProgress';
import { LoanSummary } from '../components/LoanSummary';
import { PayoffInsight } from '../components/PayoffInsight';
import { PaymentSplit } from '../components/PaymentSplit';
import { PayoffSimulator } from '../components/PayoffSimulator';
import { EditLoanSheet } from '../components/EditLoanSheet';

export function LoansScreen() {
  const dispatch = useAppDispatch();
  const openLoans = useAppSelector((state) => state.accounts.loanAccounts);
  const settledLoans = useAppSelector(selectSettledLoans);
  const loanAccounts = useMemo(() => [...openLoans, ...settledLoans], [openLoans, settledLoans]);
  const [showSettled, setShowSettled] = useState(false);
  const metadata = useAppSelector((state) => state.loans.loanMetadata);
  const refreshing = useAppSelector((state) => state.loans.loading === 'pending');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [showNumber, setShowNumber] = useState(false);

  const account = loanAccounts.find((item) => item.id === selectedId) ?? loanAccounts[0] ?? null;
  const links = useLoanLinks(account?.id ?? '', loanAccounts, metadata);
  const original = account?.id ? metadata[account.id] ?? null : null;
  const terms = links.current;
  const loan = useMemo(
    () =>
      original && terms
        ? { ...original, interestRate: terms.rate, monthlyPayment: terms.amount }
        : original,
    [original, terms]
  );
  const { history, error } = useLoanHistory(account?.id, `${links.revision}:${account?.balance ?? 0}:${JSON.stringify(loan)}:${links.prepaidKey}`);
  const progress = useLoanProgress(account, loan, history);

  const refresh = () => {
    links.refresh();
    dispatch(fetchAllAccounts());
    dispatch(fetchAllLoanMetadata());
  };

  return (
    <Screen
      style={layout.gapLg}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={refresh} tintColor={colors.primary} />}
    >
      <StackHeader
        title="Loans"
        subtitle={account?.name}
        right={
          loan && !account?.closed ? (
            <EditOnly><Pressable
              accessibilityRole="button"
              accessibilityLabel="Edit loan terms"
              style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
              onPress={() => setEditing(true)}
            >
              <Pencil size={17} color={colors.text} />
            </Pressable></EditOnly>
          ) : null
        }
      />

      {loanAccounts.length > 1 ? (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={layout.gapSm}>
          {(showSettled ? loanAccounts : openLoans).map((item) => {
            const active = item.id === account?.id;
            return (
              <Pressable
                key={item.id ?? item.name}
                style={[styles.pill, active && layout.tintPrimary]}
                onPress={() => {
                  if (item.id) setSelectedId(item.id);
                  setShowNumber(false);
                }}
              >
                <AppText variant="caption" weight="semibold" style={active ? layout.textPrimary : layout.textMuted}>
                  {item.name}
                </AppText>
              </Pressable>
            );
          })}
        </ScrollView>
      ) : null}
      {settledLoans.length ? (
        <PillButton
          label={showSettled ? 'Hide settled loans' : `Settled · ${settledLoans.length}`}
          onPress={() => setShowSettled(!showSettled)}
        />
      ) : null}

      {loanAccounts.length === 0 ? (
        <EmptyState
          icon={<Landmark size={26} color={colors.primary} />}
          title="No loan accounts yet"
          body="Add a loan account on the web, then track its payoff here."
        />
      ) : !loan || !progress ? (
        <EmptyState
          icon={<Landmark size={26} color={colors.primary} />}
          title="Loan details missing"
          body="This account has no interest rate or payment yet. Re-create it with the loan form on the web."
        />
      ) : (
        <>
          {account?.closed ? null : <EditOnly><LoanReviews key={`reviews-${account?.id}`} links={links} /></EditOnly>}
          <LoanSummary progress={progress} closed={Boolean(account?.closed)} historyFailed={error} />
          {account?.closed ? null : <PayoffInsight progress={progress} monthlyPayment={loan.monthlyPayment} />}

          {history ? <PaymentSplit key={account?.id} history={history} /> : null}

          {account?.closed ? null : <PayoffSimulator key={account?.id} balance={progress.currentBalance} loan={loan} />}

          {original?.accountNumber ? (
            <Card>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={showNumber ? 'Hide the loan account number' : 'Show the loan account number'}
                style={layout.rowBetween}
                onPress={() => setShowNumber(!showNumber)}
              >
                <AppText muted>Loan account</AppText>
                <AppText tabular>
                  {showNumber ? original.accountNumber : `•••• ${original.accountNumber.slice(-4)}`}
                </AppText>
              </Pressable>
            </Card>
          ) : null}

          <Card style={styles.detailsGrid}>
            {[
              ['Interest rate', `${loan.interestRate}%`],
              ['Monthly payment', formatCurrency(loan.monthlyPayment)],
              ['Amount borrowed', formatCurrency(loan.originalBalance)],
              [
                'Started',
                loan.loanStartDate
                  ? new Date(loan.loanStartDate).toLocaleDateString('en-IN', { month: 'short', year: 'numeric' })
                  : '—'
              ]
            ].map(([label, value]) => (
              <View key={label} style={styles.detailCell}>
                <Caption>{label}</Caption>
                <AppText weight="semibold" tabular>
                  {value}
                </AppText>
              </View>
            ))}
          </Card>
          {account?.closed ? (
            <SettlementDetails key={account.id} links={links} onReopened={refresh} />
          ) : (
            <>
              <LoanTerms key={`terms-${account?.id}`} links={links} onEditStart={() => setEditing(true)} />
              <Prepayments key={`prepaid-${account?.id}`} links={links} />
              <LinkedLoans key={`links-${account?.id}`} links={links} />
              <LoanBalanceChecks key={`checks-${account?.id}`} links={links} />
              <SettleLoan key={`settle-${account?.id}`} links={links} onSettled={refresh} />
            </>
          )}
        </>
      )}

      <EditOnly><EditLoanSheet loan={editing ? original : null} onClose={() => setEditing(false)} /></EditOnly>
    </Screen>
  );
}

const styles = StyleSheet.create({
  pill: {
    minHeight: 34,
    justifyContent: 'center',
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  },
  detailsGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    rowGap: spacing.lg
  },
  detailCell: {
    width: '50%',
    gap: spacing.xs
  }
});
