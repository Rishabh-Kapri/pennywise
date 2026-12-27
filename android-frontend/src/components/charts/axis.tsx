import { StyleSheet, View } from 'react-native';
import { AppText } from '../AppText';
import { formatCompactCurrency } from '../../utils/date';

export type ChartSeries = { key: string; label: string; color: string };
export type ChartColumn = { key: string; label: string; values: Record<string, number> };

export const AXIS_WIDTH = 46;

export function niceMax(value: number) {
  if (value <= 0) return 1;
  const magnitude = 10 ** Math.floor(Math.log10(value));
  const step = [1, 1.25, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((m) => m * magnitude >= value) ?? 10;
  return step * magnitude;
}

/** The values written down the left side of a chart. */
export function Axis({
  ticks,
  y,
  height,
  format = formatCompactCurrency
}: {
  ticks: number[];
  y: (value: number) => number;
  height: number;
  format?: (value: number) => string;
}) {
  return (
    <View style={[styles.axis, { height }]}>
      {ticks.map((tick) => (
        <AppText key={tick} variant="caption" tone="faint" tabular style={[styles.tick, { top: y(tick) - 8 }]}>
          {format(tick)}
        </AppText>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  axis: {
    width: AXIS_WIDTH,
    position: 'relative'
  },
  tick: {
    position: 'absolute',
    left: 0,
    fontSize: 11
  }
});
