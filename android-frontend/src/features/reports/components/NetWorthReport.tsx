import { View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Legend, LineChart, Stat, type ChartSeries } from '../../../components/charts';
import { LoadingStateView } from '../../../components/LoadingStateView';
import { chartColors, chartSeries } from '../../../theme';
import { formatCurrency, formatSignedCurrency } from '../../../utils/date';
import { monthLabel } from '../cashFlow';
import { useMonthPick } from '../../../components/useMonthPick';
import { Empty, MonthDetail, Section } from './reportParts';

const NET_SERIES: ChartSeries[] = [
  { key: 'netWorth', label: 'Net worth', color: chartSeries[0] },
  { key: 'cash', label: 'Cash', color: chartSeries[2] },
  { key: 'investments', label: 'Investments', color: chartColors.invested },
  { key: 'debt', label: 'Debt', color: chartColors.debt }
];

export function NetWorthReport() {
  const report = useAppSelector((state) => state.reports.netWorth);
  const loading = useAppSelector((state) => state.reports.netWorthLoading);
  const { selected, onSelect } = useMonthPick();

  if (loading === 'pending' || loading === 'idle') return <LoadingStateView label="Loading net worth" />;
  if (!report || !report.months.length) return <Empty>No data in this period</Empty>;

  // drop leading months before any account existed ("All" starts in 2020)
  const firstActive = report.months.findIndex((p) => p.assets !== 0 || p.liabilities !== 0);
  const points = (firstActive === -1 ? report.months : report.months.slice(firstActive)).map((point) => ({
    key: point.month,
    label: monthLabel(point.month),
    values: {
      netWorth: point.netWorth,
      cash: point.assets - point.investments,
      investments: point.investments,
      debt: Math.abs(point.liabilities)
    },
    loans: Math.abs(point.loans ?? 0)
  }));
  const first = points[0];
  const latest = points[points.length - 1];
  const since = monthLabel(first.key);
  const pick = selected != null ? points[selected] : null;

  return (
    <View style={layout.gapLg}>
      <View style={layout.wrap}>
        <Stat
          label="Net worth"
          color={NET_SERIES[0].color}
          value={formatCurrency(latest.values.netWorth)}
          detail={`${formatSignedCurrency(latest.values.netWorth - first.values.netWorth, true)} since ${since}`}
        />
        <Stat label="Cash" color={NET_SERIES[1].color} value={formatCurrency(latest.values.cash)} detail="Checking and savings" />
        <Stat
          label="Investments"
          color={chartColors.invested}
          value={formatCurrency(latest.values.investments)}
          detail={`${formatSignedCurrency(latest.values.investments - first.values.investments, true)} since ${since}`}
        />
        <Stat
          label="Debt"
          color={chartColors.debt}
          value={formatCurrency(latest.values.debt)}
          detail={
            latest.loans > 0
              ? `${formatCurrency(latest.loans)} in loans · ${formatCurrency(latest.values.debt - latest.loans)} other`
              : 'Cards, liabilities and loans'
          }
        />
      </View>

      <Section title="Net worth over time">
        <Legend items={NET_SERIES.map((s) => ({ label: s.label, color: s.color }))} />
        <LineChart points={points} series={NET_SERIES} height={220} selected={selected} onSelect={onSelect} />
        {pick ? (
          <MonthDetail
            title={pick.label}
            rows={NET_SERIES.map((s) => ({ label: s.label, color: s.color, value: formatCurrency(pick.values[s.key as keyof typeof pick.values]) }))}
          />
        ) : (
          <AppText variant="caption" tone="faint">
            Tap the chart for a month's figures.
          </AppText>
        )}
        {latest.loans > 0 ? (
          <AppText variant="caption" tone="faint">
            Loan balances come from each loan's rate and recorded payments, so the interest part of every EMI isn't
            counted as repaid.
          </AppText>
        ) : null}
      </Section>
    </View>
  );
}
