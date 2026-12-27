import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { AppText, Caption } from '../../components/AppText';
import { Card } from '../../components/Card';
import { BarChart, Legend } from '../../components/charts';
import { chartColors, colors } from '../../theme';
import { formatCurrency, formatMonthShort, getSelectedMonthInHumanFormat } from '../../utils/date';
import { runningLeft, whyText, type MonthPreviews } from './forecast';
import { layout } from '../../components/layout';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

/** What the next months will ask for, and the income that has to pay for it. */
export function MonthsAhead() {
  const { data, error } = useResource<MonthPreviews>('planning/preview?count=6');
  const [at, setAt] = useState<number | null>(null);
  const [open, setOpen] = useState('');
  if (!data) return <AppText muted>{error || 'Loading…'}</AppText>;
  const left = runningLeft(data);
  const picked = at === null ? undefined : data.months[at];
  const series = [
    { key: 'income', label: 'Income expected', color: chartColors.income },
    { key: 'needed', label: 'Needed', color: colors.primary }
  ];
  return (
    <Card style={layout.gapMd}>
      <AppText variant="heading">Months ahead</AppText>
      <Legend items={series.map((s) => ({ ...s, value: picked ? formatCurrency(picked[s.key as 'income' | 'needed']) : undefined }))} />
      <Caption>{picked ? getSelectedMonthInHumanFormat(picked.month) : 'Tap the chart to see a month'}</Caption>
      <BarChart
        mode="grouped"
        height={160}
        columns={data.months.map((m) => ({ key: m.month, label: formatMonthShort(m.month, false), values: { income: m.income, needed: m.needed } }))}
        series={series}
        selected={at}
        onSelect={setAt}
      />
      {data.months.map((m, i) => (
        <Pressable
          key={m.month}
          accessibilityRole="button"
          accessibilityState={{ expanded: open === m.month }}
          style={styles.line}
          onPress={() => setOpen(open === m.month ? '' : m.month)}
        >
          <View style={layout.rowSm}>
            <AppText style={layout.grow}>{getSelectedMonthInHumanFormat(m.month)}</AppText>
            <AppText tabular tone={left[i] < 0 ? 'danger' : undefined}>
              {formatCurrency(Math.abs(left[i]))} {left[i] < 0 ? 'short by then' : 'left by then'}
            </AppText>
          </View>
          <Caption>
            {formatCurrency(m.toAssign)} still to find
            {m.assigned > 0 ? `, ${formatCurrency(m.assigned)} assigned already` : ''}
          </Caption>
          {open === m.month ? (
            <View style={styles.detail}>
              {m.lines.map((l) => (
                <View key={l.id ?? l.name} style={layout.rowSm}>
                  <AppText variant="caption" style={layout.grow}>
                    {l.name} · {whyText[l.why]}
                    {l.overspent ? `, plus ${formatCurrency(l.overspent)} overspent` : ''}
                  </AppText>
                  <AppText variant="caption" tabular>
                    {formatCurrency(l.needed)}
                    {l.assigned ? ` · ${formatCurrency(l.assigned)} assigned` : ''}
                  </AppText>
                </View>
              ))}
              {m.lines.length ? null : <AppText variant="caption">Nothing known yet.</AppText>}
            </View>
          ) : null}
        </Pressable>
      ))}
      <Caption>
        Income here is only expected. It isn’t in Ready to Assign ({formatCurrency(data.readyToAssign)}) until it arrives.
      </Caption>
    </Card>
  );
}
