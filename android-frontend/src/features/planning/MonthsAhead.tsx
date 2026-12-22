import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Card } from '../../components/Card';
import { formatCurrency, getSelectedMonthInHumanFormat } from '../../utils/date';
import { runningLeft, whyText, type MonthPreviews } from './forecast';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

/** What the next months will ask for, and the income that has to pay for it. */
export function MonthsAhead() {
  const { data, error } = useResource<MonthPreviews>('planning/preview?count=6');
  const [open, setOpen] = useState('');
  if (!data) return <AppText muted>{error || 'Loading…'}</AppText>;
  const left = runningLeft(data);
  return (
    <Card style={styles.block}>
      <AppText variant="heading">Months ahead</AppText>
      <AppText variant="caption" muted>
        Income here is only expected. It isn’t in Ready to Assign ({formatCurrency(data.readyToAssign)}) until it arrives.
      </AppText>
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
            Needs {formatCurrency(m.needed)} · {formatCurrency(m.assigned)} assigned already · {formatCurrency(m.toAssign)} still to find ·{' '}
            {formatCurrency(m.income)} of income expected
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
    </Card>
  );
}
