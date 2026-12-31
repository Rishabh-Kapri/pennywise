import { View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { BarChart, Legend, RowBar } from '../../../components/charts';
import { LoadingStateView } from '../../../components/LoadingStateView';
import { chartColors, chartSeries } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { formatPercent, monthLabel, shareOfIncome } from '../cashFlow';
import { Dot, Empty, MonthDetail, Section } from './reportParts';
import { useCashFlowSummary } from '../useCashFlowSummary';
import { useMonthPick } from '../../../components/useMonthPick';
import { stackedSeries } from '../stackedSeries';

const MAX_SOURCES = 5;

function NotIncomeRow({ label, amount, color }: { label: string; amount: number; color: string }) {
  return (
    <View style={layout.rowSm}>
      <Dot color={color} />
      <AppText variant="caption" style={layout.grow}>
        {label}
      </AppText>
      <AppText variant="caption" weight="semibold" tabular>
        {formatCurrency(amount)}
      </AppText>
    </View>
  );
}

export function IncomeReport() {
  const { summary, loading } = useCashFlowSummary();
  const { selected, onSelect } = useMonthPick();

  if (!summary) return loading ? <LoadingStateView label="Loading income" /> : <Empty>No data in this period</Empty>;

  const sources = summary.incomeSources;
  const named = sources.slice(0, sources.length > MAX_SOURCES ? MAX_SOURCES - 1 : MAX_SOURCES);
  const rest = sources.slice(named.length);
  const colorOf = (id: string) => {
    const i = named.findIndex((source) => source.id === id);
    return i === -1 ? chartColors.other : chartSeries[i];
  };
  const { series, columns } = stackedSeries(summary.months, named, rest, colorOf);
  const pick = selected != null ? columns[selected] : null;
  const monthCount = Math.max(summary.months.length, 1);
  const max = Math.max(...sources.map((source) => source.total), 1);

  const withdrawals = summary.assetAccounts.filter((account) => account.in > 0.5);
  const borrowing = summary.debtAccounts.filter((account) => account.in > 0.5);

  return (
    <View style={layout.gapLg}>
      {sources.length ? (
        <>
          <Section title="Income sources">
            {sources.map((source) => (
              <View key={source.id} style={layout.gapXs}>
                <View style={layout.rowSm}>
                  <Dot color={colorOf(source.id)} />
                  <AppText weight="medium" numberOfLines={1} style={layout.grow}>
                    {source.name}
                  </AppText>
                  <AppText weight="semibold" tabular>
                    {formatCurrency(source.total)}
                  </AppText>
                </View>
                <RowBar value={source.total} max={max} color={colorOf(source.id)} />
                <AppText variant="caption" tone="faint">
                  {formatPercent(shareOfIncome(source.total, summary.income))} of income ·{' '}
                  {formatCurrency(source.total / monthCount)}/mo · paid {source.activeMonths} of {summary.months.length}{' '}
                  months
                </AppText>
              </View>
            ))}
          </Section>
          <Section title="Income by month">
            <Legend items={series.map((s) => ({ label: s.label, color: s.color }))} />
            <BarChart columns={columns} series={series} height={200} selected={selected} onSelect={onSelect} />
            {pick ? (
              <MonthDetail
                title={monthLabel(pick.key)}
                rows={series
                  .filter((s) => (pick.values[s.key] ?? 0) > 0)
                  .map((s) => ({ label: s.label, color: s.color, value: formatCurrency(pick.values[s.key] ?? 0) }))}
                footer={`Total ${formatCurrency(summary.incomeMonthly[pick.key] ?? 0)}`}
              />
            ) : null}
          </Section>
        </>
      ) : (
        <Empty>No earned income in this period</Empty>
      )}

      {withdrawals.length || borrowing.length || summary.opening > 0 ? (
        <Section title="Came in, but not income">
          <Caption>
            This money landed in your budget accounts but wasn't earned, so it's left out of income and the spend rate.
          </Caption>
          {withdrawals.map((account) => (
            <NotIncomeRow
              key={account.id}
              label={`Taken out of ${account.name}`}
              amount={account.in}
              color={chartColors.invested}
            />
          ))}
          {borrowing.map((account) => (
            <NotIncomeRow
              key={account.id}
              label={`Borrowed from ${account.name}`}
              amount={account.in}
              color={chartColors.debt}
            />
          ))}
          {summary.opening > 0 ? (
            <NotIncomeRow label="Opening balances" amount={summary.opening} color={chartColors.cash} />
          ) : null}
        </Section>
      ) : null}
    </View>
  );
}
