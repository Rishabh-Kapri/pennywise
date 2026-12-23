import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Card } from '../../components/Card';
import { LineChart } from '../../components/charts';
import { colors } from '../../theme';
import { formatCurrency, formatMonthShort } from '../../utils/date';
import { TITLES, healthValue, known, type Health, type Indicator } from './health';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

function IndicatorCard({ i }: { i: Indicator }) {
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState<number | null>(null);
  const say = (v: number | null) => healthValue(i, v, formatCurrency);
  const points = known(i);
  const picked = at === null ? undefined : points[at];
  return (
    <Card style={styles.block}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpen(!open)}>
        <View style={styles.row}>
          <AppText muted style={styles.grow}>
            {TITLES[i.key]}
          </AppText>
          <AppText variant="heading" tabular>
            {say(i.value)}
          </AppText>
        </View>
        {i.note ? (
          <AppText variant="caption" muted>
            {i.note}
          </AppText>
        ) : null}
      </Pressable>
      {points.length > 1 && points.some((p) => p.value !== points[0].value) ? (
        <>
          <AppText variant="caption" muted tabular>
            {picked ? `${formatMonthShort(picked.month)} · ${say(picked.value)}` : 'Tap the chart to see a month'}
          </AppText>
          <LineChart
            height={120}
            format={i.unit === 'money' ? undefined : (v) => `${Math.round(v * 10) / 10}${i.unit === 'percent' ? '%' : ''}`}
            points={points.map((p) => ({ key: p.month, label: formatMonthShort(p.month, false), values: { value: p.value } }))}
            series={[{ key: 'value', label: TITLES[i.key], color: colors.primary }]}
            selected={at}
            onSelect={setAt}
          />
        </>
      ) : null}
      {open ? (
        <View style={styles.detail}>
          {i.inputs.map((x) => (
            <View key={x.label} style={styles.row}>
              <AppText variant="caption" style={styles.grow}>
                {x.label}
              </AppText>
              <AppText variant="caption" tabular>
                {formatCurrency(x.amount)}
                {x.unit ? ` ${x.unit}` : ''}
              </AppText>
            </View>
          ))}
        </View>
      ) : null}
    </Card>
  );
}

/** Seven indicators side by side. There's no combined score. */
export function HealthTab() {
  const { data, error } = useResource<Health>('planning/health');
  if (!data) return <AppText muted>{error || 'Loading…'}</AppText>;
  return data.indicators.map((i) => <IndicatorCard key={i.key} i={i} />);
}
