import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Card } from '../../components/Card';
import { BarChart, Legend } from '../../components/charts';
import { chartColors, colors } from '../../theme';
import { formatCurrency, formatMonthShort, getSelectedMonthInHumanFormat } from '../../utils/date';
import { runningLeft, whyText, type MonthPreviews } from './forecast';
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
    <Card style={styles.block}>
      <AppText variant="heading">Months ahead</AppText>
      <Legend items={series.map((s) => ({ ...s, value: picked ? formatCurrency(picked[s.key as 'income' | 'needed']) : undefined }))} />
      <AppText variant="caption" muted>
        {picked ? getSelectedMonthInHumanFormat(picked.month) : 'Tap the chart to see a month'}
      </AppText>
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
          <View style={styles.row}>
            <AppText style={styles.grow}>{getSelectedMonthInHumanFormat(m.month)}</AppText>
            <AppText tabular tone={left[i] < 0 ? 'danger' : undefined}>
              {formatCurrency(Math.abs(left[i]))} {left[i] < 0 ? 'short by then' : 'left by then'}
            </AppText>
          </View>
          <AppText variant="caption" muted>
            {formatCurrency(m.toAssign)} still to find
            {m.assigned > 0 ? `, ${formatCurrency(m.assigned)} assigned already` : ''}
          </AppText>
          {open === m.month ? (
            <View style={styles.detail}>
              {m.lines.map((l) => (
                <View key={l.id ?? l.name} style={styles.row}>
                  <AppText variant="caption" style={styles.grow}>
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
      <AppText variant="caption" muted>
        Income here is only expected. It isn’t in Ready to Assign ({formatCurrency(data.readyToAssign)}) until it arrives.
      </AppText>
    </Card>
  );
}
