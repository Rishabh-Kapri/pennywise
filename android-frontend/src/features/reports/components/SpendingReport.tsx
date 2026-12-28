import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { BarChart, Legend } from '../../../components/charts';
import { LoadingStateView } from '../../../components/LoadingStateView';
import { chartColors, chartSeries, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { monthLabel, type GroupSummary } from '../cashFlow';
import { useCashFlowSummary } from '../useCashFlowSummary';
import { useMonthPick } from '../../../components/useMonthPick';
import { Empty, MonthDetail, Section } from './reportParts';
import { stackedSeries } from '../stackedSeries';
import { SpendingGroupRow } from './SpendingGroupRow';

/** Top spending groups keep a fixed series color; the rest fold into Other. */
function colorGroups(groups: GroupSummary[]): Map<string, string> {
  const map = new Map<string, string>();
  const spent = groups.filter((group) => group.treatment !== 'saving' && group.total > 0);
  const named = spent.length > chartSeries.length ? chartSeries.length - 1 : chartSeries.length;
  spent.forEach((group, i) => map.set(group.id, i < named ? chartSeries[i] : chartColors.other));
  return map;
}

export function SpendingReport() {
  const { summary, loading } = useCashFlowSummary();
  const [expanded, setExpanded] = useState<string | null>(null);
  const { selected, onSelect } = useMonthPick();

  if (!summary) return loading ? <LoadingStateView label="Loading spending" /> : <Empty>No data in this period</Empty>;
  if (!summary.groups.length) return <Empty>No spending in this period</Empty>;

  const groupColors = colorGroups(summary.groups);
  const monthCount = Math.max(summary.months.length, 1);
  const spent = summary.groups.filter((group) => group.treatment !== 'saving');
  const saving = summary.groups.filter((group) => group.treatment === 'saving');
  // scale bars to everyday groups so one huge one-off doesn't flatten the rest
  const everyday = summary.groups.filter((group) => group.treatment === 'spending');
  const max = Math.max(...(everyday.length ? everyday : summary.groups).map((group) => group.total), 1);

  const named = spent.filter((group) => groupColors.has(group.id) && groupColors.get(group.id) !== chartColors.other);
  const rest = spent.filter((group) => !named.includes(group));
  const { series, columns } = stackedSeries(summary.months, named, rest, (id) => groupColors.get(id) as string);
  const pick = selected != null ? columns[selected] : null;

  const renderGroup = (group: GroupSummary) => (
    <SpendingGroupRow
      key={group.id}
      group={group}
      color={group.treatment === 'saving' ? chartColors.invested : groupColors.get(group.id) ?? chartColors.other}
      max={max}
      income={summary.income}
      monthCount={monthCount}
      open={expanded === group.id}
      onToggle={() => setExpanded(expanded === group.id ? null : group.id)}
    />
  );

  return (
    <View style={layout.gapLg}>
      <Section title="Spending by group">
        <Caption>
          Mark groups that won't recur (a house, a wedding) as One-off to see your everyday spend rate, and groups that
          are really money set aside as Saving to count them with investments. Tap a group to change it.
        </Caption>
        {spent.map(renderGroup)}
        {saving.length ? (
          <>
            <AppText variant="label" tone="faint" style={styles.subhead}>
              Counted as saving
            </AppText>
            {saving.map(renderGroup)}
          </>
        ) : null}
      </Section>

      <Section title="Spending trend">
        <Legend items={series.map((s) => ({ label: s.label, color: s.color }))} />
        <BarChart columns={columns} series={series} height={220} selected={selected} onSelect={onSelect} />
        {pick ? (
          <MonthDetail
            title={monthLabel(pick.key)}
            rows={series
              .filter((s) => (pick.values[s.key] ?? 0) > 0)
              .reverse()
              .map((s) => ({ label: s.label, color: s.color, value: formatCurrency(pick.values[s.key] ?? 0) }))}
            footer={`Total ${formatCurrency(Object.values(pick.values).reduce((sum, v) => sum + v, 0))}`}
          />
        ) : null}
      </Section>
    </View>
  );
}

const styles = StyleSheet.create({
  subhead: {
    marginTop: spacing.sm
  }
});
