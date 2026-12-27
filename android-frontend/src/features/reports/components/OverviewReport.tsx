import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { BarChart, Legend, Segmented, StackBar, Stat, type ChartSeries } from '../../../components/charts';
import { LoadingStateView } from '../../../components/LoadingStateView';
import { chartColors } from '../../../theme';
import { formatCurrency, formatSignedCurrency } from '../../../utils/date';
import { formatPercent, monthLabel, shareOfIncome } from '../cashFlow';
import { insight, moneyFlow, type FlowItem } from '../moneyFlow';
import { Dot, Empty, MonthDetail, Note, Section } from './reportParts';
import { useCashFlowSummary } from '../useCashFlowSummary';
import { useMonthPick } from '../../../components/useMonthPick';

function FlowBlock({ title, items, scale, income }: { title: string; items: FlowItem[]; scale: number; income: number }) {
  const visible = items.filter((item) => item.value > 0.5);
  const total = visible.reduce((sum, item) => sum + item.value, 0);
  return (
    <View style={layout.gapSm}>
      <View style={layout.rowSm}>
        <AppText weight="semibold" style={layout.grow}>
          {title}
        </AppText>
        <AppText weight="semibold" tabular>
          {formatCurrency(total)}
        </AppText>
      </View>
      <StackBar segments={visible} scale={scale} />
      {visible.map((item) => (
        <View key={item.key} style={layout.rowSm}>
          <Dot color={item.color} />
          <View style={layout.grow}>
            <AppText variant="caption">{item.label}</AppText>
            {item.hint ? (
              <AppText variant="caption" tone="faint">
                {item.hint}
              </AppText>
            ) : null}
          </View>
          <AppText variant="caption" weight="semibold" tabular>
            {formatCurrency(item.value)}
          </AppText>
          <AppText variant="caption" tone="faint" tabular style={styles.share}>
            {formatPercent(shareOfIncome(item.value, income))}
          </AppText>
        </View>
      ))}
    </View>
  );
}

export function OverviewReport() {
  const { summary, loading } = useCashFlowSummary();
  const { selected, onSelect } = useMonthPick();
  const [everydayOnly, setEverydayOnly] = useState(false);

  if (!summary) return loading ? <LoadingStateView label="Crunching the numbers" /> : <Empty>No data in this period</Empty>;

  const totalSpent = summary.spending + summary.oneOff;
  const monthCount = Math.max(summary.months.length, 1);
  const leftOver = summary.income - totalSpent;
  const netInvested = summary.invested - summary.withdrawn;
  const hasOneOff = summary.oneOff > 0;

  const { sources, uses, scale } = moneyFlow(summary);

  const series: ChartSeries[] = [
    { key: 'income', label: 'Earned income', color: chartColors.income },
    { key: 'out', label: everydayOnly || !hasOneOff ? 'Spending' : 'Spending + one-off', color: chartColors.spending }
  ];
  const columns = summary.months.map((month) => ({
    key: month,
    label: monthLabel(month, summary.months.length > 12),
    values: {
      income: summary.incomeMonthly[month] ?? 0,
      // a net-refund month shows as zero spending rather than a negative bar
      out:
        Math.max(summary.spendingMonthly[month] ?? 0, 0) +
        (everydayOnly ? 0 : Math.max(summary.oneOffMonthly[month] ?? 0, 0))
    }
  }));
  const pick = selected != null ? summary.months[selected] : null;
  const hasTransfers = summary.assetAccounts.length > 0 || summary.debtAccounts.length > 0;

  return (
    <View style={layout.gapLg}>
      <View style={layout.wrap}>
        <Stat
          label="Earned income"
          color={chartColors.income}
          value={formatCurrency(summary.income)}
          detail={`${formatCurrency(summary.income / monthCount)} a month`}
        />
        <Stat
          label="Spent"
          color={chartColors.spending}
          value={formatCurrency(totalSpent)}
          detail={`${formatPercent(shareOfIncome(totalSpent, summary.income))} of income${
            hasOneOff ? ` · ${formatPercent(shareOfIncome(summary.spending, summary.income))} without one-offs` : ''
          }`}
        />
        <Stat
          label={leftOver >= 0 ? 'Left over' : 'Spent beyond income'}
          value={formatCurrency(Math.abs(leftOver))}
          tone={leftOver >= 0 ? undefined : 'danger'}
          detail={
            summary.income > 0
              ? `Savings rate ${formatPercent(shareOfIncome(leftOver, summary.income))}`
              : 'No earned income in this period'
          }
        />
        <Stat
          label={netInvested >= 0 ? 'Net invested' : 'Net withdrawn'}
          color={chartColors.invested}
          value={formatCurrency(Math.abs(netInvested))}
          detail={`${formatCurrency(summary.invested)} in · ${formatCurrency(summary.withdrawn)} out`}
        />
      </View>

      <Section title="Where the money came from and went">
        <AppText muted>{insight(summary)}</AppText>
        <FlowBlock title="Money in" items={sources} scale={scale} income={summary.income} />
        <FlowBlock title="Money out" items={uses} scale={scale} income={summary.income} />
        <AppText variant="caption" tone="faint">
          Percentages are of earned income.
        </AppText>
      </Section>

      <Section
        title="Month by month"
        right={
          hasOneOff ? (
            <Segmented
              options={[
                { value: 'all', label: 'All' },
                { value: 'everyday', label: 'Everyday' }
              ]}
              value={everydayOnly ? 'everyday' : 'all'}
              onChange={(value) => setEverydayOnly(value === 'everyday')}
            />
          ) : null
        }
      >
        <Legend items={series.map((s) => ({ label: s.label, color: s.color }))} />
        <BarChart columns={columns} series={series} mode="grouped" selected={selected} onSelect={onSelect} />
        {pick ? (
          <MonthDetail
            title={monthLabel(pick)}
            rows={[
              { label: 'Earned income', color: chartColors.income, value: formatCurrency(summary.incomeMonthly[pick] ?? 0) },
              { label: 'Spending', color: chartColors.spending, value: formatCurrency(summary.spendingMonthly[pick] ?? 0) },
              ...(hasOneOff
                ? [{ label: 'One-off', color: chartColors.oneOff, value: formatCurrency(summary.oneOffMonthly[pick] ?? 0) }]
                : []),
              {
                label: 'Net invested',
                color: chartColors.invested,
                value: formatSignedCurrency((summary.investedMonthly[pick] ?? 0) - (summary.withdrawnMonthly[pick] ?? 0))
              }
            ]}
            footer={`Spent ${formatPercent(
              shareOfIncome(
                (summary.spendingMonthly[pick] ?? 0) + (summary.oneOffMonthly[pick] ?? 0),
                summary.incomeMonthly[pick] ?? 0
              )
            )} of income`}
          />
        ) : (
          <AppText variant="caption" tone="faint">
            Tap a month for its numbers.
          </AppText>
        )}
      </Section>

      {hasTransfers || summary.opening > 0 ? (
        <Note>
          {hasTransfers ? (
            <Caption>
              Money moved to or from asset, loan and liability accounts is never counted as income or spending,
              whichever category it was filed under.
            </Caption>
          ) : null}
          {summary.recategorizedCount > 0 ? (
            <Caption>
              {summary.recategorizedCount === 1 ? 'One transfer' : `${summary.recategorizedCount} transfers`} out of
              asset accounts ({formatCurrency(summary.recategorizedAmount)}) went straight to a category; they count as
              withdrawals here too. Nothing to clean up.
            </Caption>
          ) : null}
          {summary.opening > 0 ? (
            <Caption>Opening balances ({formatCurrency(summary.opening)}) aren't counted as income.</Caption>
          ) : null}
        </Note>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  share: {
    width: 42,
    textAlign: 'right'
  }
});
