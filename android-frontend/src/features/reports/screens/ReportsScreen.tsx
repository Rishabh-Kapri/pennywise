import { useEffect, useState } from 'react';
import { Pressable, RefreshControl, ScrollView, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { SyncNotice } from '../../mail/SyncNotice';
import { useReportPeople } from '../useReportPeople';
import { layout } from '../../../components/layout';
import { ChoiceChips, PillButton } from '../../../components/Form';
import { AppText, Caption } from '../../../components/AppText';
import { Screen } from '../../../components/Screen';
import type { RootNavigation } from '../../../navigation/types';
import { colors, radii, spacing } from '../../../theme';
import { getSelectedMonthInHumanFormat } from '../../../utils/date';
import { IncomeReport } from '../components/IncomeReport';
import { InvestingReport } from '../components/InvestingReport';
import { NetWorthReport } from '../components/NetWorthReport';
import { OverviewReport } from '../components/OverviewReport';
import { SpendingReport } from '../components/SpendingReport';
import {
  fetchCashFlowReport,
  fetchNetWorthReport,
  invalidateReports,
  loadGroupTreatments,
  setPerson,
  setRangePreset,
  type RangePreset
} from '../store/reportSlice';
import type { ReportTab } from '../types';

const TABS: { key: ReportTab; label: string }[] = [
  { key: 'overview', label: 'Overview' },
  { key: 'spending', label: 'Spending' },
  { key: 'income', label: 'Income' },
  { key: 'investing', label: 'Investing' },
  { key: 'networth', label: 'Net worth' }
];

const PRESETS: { key: RangePreset; label: string }[] = [
  { key: '3m', label: '3M' },
  { key: '6m', label: '6M' },
  { key: '12m', label: '12M' },
  { key: 'ytd', label: 'YTD' },
  { key: 'all', label: 'All' }
];

// Mobile take on react-frontend's Reports tabs: same numbers from the same
// `reports/cashflow` classification, with tap-to-inspect charts and lists in
// place of the wide month tables.
export function ReportsScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<RootNavigation>();
  const [tab, setTab] = useState<ReportTab>('overview');
  const { range, preset, person, cashFlowLoading, netWorthLoading, error } = useAppSelector((state) => state.reports);
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);

  const people = useReportPeople(budgetId);

  useEffect(() => {
    dispatch(loadGroupTreatments());
  }, [dispatch]);

  // A range change (or a budget switch) resets the reports to IDLE, so only
  // what the visible tab needs is fetched; the four cash-flow tabs share one.
  useEffect(() => {
    if (!budgetId) return;
    if (tab === 'networth') {
      if (netWorthLoading === 'idle') dispatch(fetchNetWorthReport({ ...range, person }));
    } else if (cashFlowLoading === 'idle') {
      dispatch(fetchCashFlowReport({ ...range, person }));
    }
  }, [dispatch, tab, range, person, cashFlowLoading, netWorthLoading, budgetId]);

  const refreshing = (tab === 'networth' ? netWorthLoading : cashFlowLoading) === 'pending';

  return (
    <Screen
      style={layout.gapLg}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={() => dispatch(invalidateReports())} tintColor={colors.primary} />
      }
    >
      <View>
        <AppText variant="title">Reports</AppText>
        <Caption>
          {getSelectedMonthInHumanFormat(range.startMonth)} – {getSelectedMonthInHumanFormat(range.endMonth)}
        </Caption>
      </View>

      <ChoiceChips options={people.options} value={person} onChange={(value) => dispatch(setPerson(value))} />
      {people.failed && <PillButton label="Couldn’t load people. Retry" onPress={people.retry} />}
      {!!person && <Caption>
        Income and spending follow the saved recipient or payer. Investments, debt and net worth use current ownership.
      </Caption>}

      <View style={styles.presets}>
        {PRESETS.map((option) => {
          const active = option.key === preset;
          return (
            <Pressable
              key={option.key}
              style={[styles.preset, active && layout.tintPrimary]}
              onPress={() => dispatch(setRangePreset(option.key))}
            >
              <AppText variant="caption" weight="semibold" style={active ? layout.textPrimary : layout.textMuted}>
                {option.label}
              </AppText>
            </Pressable>
          );
        })}
      </View>

      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={layout.gapLg}>
        {TABS.map((option) => {
          const active = option.key === tab;
          return (
            <Pressable key={option.key} style={[styles.tab, active && styles.tabActive]} onPress={() => setTab(option.key)}>
              <AppText weight="semibold" style={active ? layout.textPrimary : layout.textMuted}>
                {option.label}
              </AppText>
            </Pressable>
          );
        })}
      </ScrollView>

      <SyncNotice />
      {error ? (
        <AppText variant="caption" tone="danger">
          {error}
        </AppText>
      ) : null}

      {tab === 'overview' ? <OverviewReport /> : null}
      {tab === 'spending' ? <SpendingReport /> : null}
      {tab === 'income' ? <IncomeReport /> : null}
      {tab === 'investing' ? <InvestingReport onOpenLoans={() => navigation.navigate('Loans')} /> : null}
      {tab === 'networth' ? <NetWorthReport /> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  presets: {
    flexDirection: 'row',
    backgroundColor: colors.surface,
    borderRadius: radii.full,
    padding: 3
  },
  preset: {
    flex: 1,
    minHeight: 32,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radii.full
  },
  tab: {
    paddingVertical: spacing.sm,
    borderBottomWidth: 2,
    borderBottomColor: 'transparent'
  },
  tabActive: {
    borderBottomColor: colors.primary
  }
});
