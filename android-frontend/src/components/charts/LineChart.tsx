import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path, Polyline } from 'react-native-svg';
import { layout } from '../layout';
import { AppText } from '../AppText';
import { chartColors, colors } from '../../theme';
import { formatCompactCurrency } from '../../utils/date';
import { AXIS_WIDTH, Axis, niceMax, type ChartColumn, type ChartSeries } from './axis';

/**
 * Lines over months; the first series gets a soft area fill. Tapping a point
 * selects it.
 */
export function LineChart({
  points,
  series,
  height = 200,
  format = formatCompactCurrency,
  selected,
  onSelect
}: {
  points: ChartColumn[];
  series: ChartSeries[];
  height?: number;
  /** Writes the axis values; rupees unless told otherwise. */
  format?: (value: number) => string;
  selected?: number | null;
  onSelect?: (index: number) => void;
}) {
  const [width, setWidth] = useState(0);
  const values = points.flatMap((point) => series.map((s) => point.values[s.key] ?? 0));
  const rawMax = Math.max(...values, 0);
  const rawMin = Math.min(...values, 0);
  const max = niceMax(rawMax);
  const min = rawMin < 0 ? -niceMax(-rawMin) : 0;
  const span = max - min || 1;
  const plotWidth = Math.max(width - AXIS_WIDTH, 0);
  const stepX = points.length > 1 ? plotWidth / (points.length - 1) : 0;
  const x = (i: number) => (points.length > 1 ? i * stepX : plotWidth / 2);
  const y = (v: number) => height - ((v - min) / span) * height;
  const ticks = [max, (max + min) / 2, min];
  const labelEvery = Math.max(1, Math.ceil(points.length / 6));

  return (
    <View onLayout={(event) => setWidth(event.nativeEvent.layout.width)}>
      <View style={styles.chart}>
        <Axis ticks={ticks} y={y} height={height} format={format} />
        <View style={[styles.plotArea, { height }]}>
          {plotWidth > 0 ? (
            <Svg width={plotWidth} height={height}>
              {ticks.map((tick) => (
                <Line key={tick} x1={0} x2={plotWidth} y1={y(tick)} y2={y(tick)} stroke={chartColors.grid} strokeWidth={1} />
              ))}
              {series.map((s, si) => {
                const coords = points.map((point, i) => `${x(i)},${y(point.values[s.key] ?? 0)}`);
                return si === 0 && points.length > 1 ? (
                  <Path
                    key={`${s.key}-area`}
                    d={`M${x(0)},${y(Math.max(min, 0))} L${coords.join(' L')} L${x(points.length - 1)},${y(Math.max(min, 0))} Z`}
                    fill={s.color}
                    fillOpacity={0.12}
                  />
                ) : null;
              })}
              {series.map((s) => (
                <Polyline
                  key={s.key}
                  points={points.map((point, i) => `${x(i)},${y(point.values[s.key] ?? 0)}`).join(' ')}
                  fill="none"
                  stroke={s.color}
                  strokeWidth={2}
                  strokeLinejoin="round"
                />
              ))}
              {selected != null && points[selected] ? (
                <>
                  <Line x1={x(selected)} x2={x(selected)} y1={0} y2={height} stroke={colors.borderLight} strokeWidth={1} />
                  {series.map((s) => (
                    <Circle
                      key={s.key}
                      cx={x(selected)}
                      cy={y(points[selected].values[s.key] ?? 0)}
                      r={4}
                      fill={s.color}
                      stroke={colors.surface}
                      strokeWidth={2}
                    />
                  ))}
                </>
              ) : null}
            </Svg>
          ) : null}
          {/* tap targets, one per point */}
          <View style={StyleSheet.absoluteFill}>
            <View style={styles.tapRow}>
              {points.map((point, i) => (
                <Pressable
                  key={point.key}
                  accessibilityLabel={point.label}
                  style={layout.fill}
                  onPress={() => onSelect?.(i)}
                />
              ))}
            </View>
          </View>
        </View>
      </View>
      <View style={[styles.lineLabels, { marginLeft: AXIS_WIDTH }]}>
        {points.map((point, i) =>
          i % labelEvery === 0 || i === points.length - 1 ? (
            <AppText
              key={point.key}
              variant="caption"
              tone="faint"
              style={[styles.lineLabel, { left: Math.min(Math.max(x(i) - 24, 0), plotWidth - 48) }]}
            >
              {point.label}
            </AppText>
          ) : null
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  chart: {
    flexDirection: 'row'
  },
  plotArea: {
    flex: 1,
    position: 'relative'
  },
  tapRow: {
    flex: 1,
    flexDirection: 'row'
  },
  lineLabels: {
    height: 18,
    marginTop: 4,
    position: 'relative'
  },
  lineLabel: {
    position: 'absolute',
    width: 48,
    textAlign: 'center',
    fontSize: 11
  }
});
