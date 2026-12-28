import { useRef, useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, View, type LayoutChangeEvent } from 'react-native';
import { AppText } from '../AppText';
import { chartColors, colors, radii } from '../../theme';
import { AXIS_WIDTH, Axis, niceMax, type ChartColumn, type ChartSeries } from './axis';

type BarChartProps = {
  columns: ChartColumn[];
  series: ChartSeries[];
  /** stacked: one bar per column; grouped: side by side per series */
  mode?: 'stacked' | 'grouped';
  height?: number;
  selected?: number | null;
  onSelect?: (index: number) => void;
};

const MIN_COLUMN = 30;

/** How far the tallest column reaches above and below zero. */
function barExtent(columns: ChartColumn[], series: ChartSeries[], mode: 'stacked' | 'grouped') {
  let top = 0;
  let bottom = 0;
  for (const column of columns) {
    if (mode === 'stacked') {
      let pos = 0;
      let neg = 0;
      for (const s of series) {
        const v = column.values[s.key] ?? 0;
        if (v >= 0) pos += v;
        else neg += v;
      }
      top = Math.max(top, pos);
      bottom = Math.min(bottom, neg);
    } else {
      for (const s of series) {
        const v = column.values[s.key] ?? 0;
        top = Math.max(top, v);
        bottom = Math.min(bottom, v);
      }
    }
  }
  return { top, bottom };
}

/**
 * Vertical bars per column. Negative values hang below the zero line (e.g.
 * net withdrawn). Columns scroll sideways once they'd be narrower than a tap.
 */
export function BarChart({ columns, series, mode = 'stacked', height = 200, selected, onSelect }: BarChartProps) {
  const [width, setWidth] = useState(0);
  const scrollRef = useRef<ScrollView>(null);
  const scrolled = useRef(false);

  const { top, bottom } = barExtent(columns, series, mode);
  const maxTop = niceMax(top);
  const maxBottom = bottom < 0 ? niceMax(-bottom) : 0;
  const span = maxTop + maxBottom || 1;
  const zeroY = (maxTop / span) * height;
  const y = (value: number) => zeroY - (value / span) * height;
  const scale = (value: number) => (Math.abs(value) / span) * height;

  const plotWidth = Math.max(width - AXIS_WIDTH, 0);
  const columnWidth = columns.length ? Math.max(plotWidth / columns.length, MIN_COLUMN) : 0;
  const contentWidth = columnWidth * columns.length;
  const barWidth = Math.min(columnWidth * (mode === 'grouped' ? 0.36 : 0.56), mode === 'grouped' ? 12 : 22);

  const ticks = [maxTop, maxTop / 2, 0, ...(maxBottom ? [-maxBottom] : [])];

  const renderColumn = (column: ChartColumn, index: number) => {
    const isSelected = selected === index;
    const dim = selected != null && !isSelected;
    let bars: ReactNode;
    if (mode === 'stacked') {
      let up = 0;
      let down = 0;
      bars = series.map((s) => {
        const v = column.values[s.key] ?? 0;
        if (!v) return null;
        const h = scale(v);
        const barTop = v >= 0 ? zeroY - up - h : zeroY + down;
        if (v >= 0) up += h;
        else down += h;
        return (
          <View
            key={s.key}
            style={[styles.bar, { top: barTop, height: Math.max(h, 1), width: barWidth, backgroundColor: s.color }]}
          />
        );
      });
    } else {
      bars = (
        <View style={[styles.group, { width: barWidth * series.length + 2 * (series.length - 1) }]}>
          {series.map((s, i) => {
            const v = column.values[s.key] ?? 0;
            const h = scale(v);
            return (
              <View
                key={s.key}
                style={[
                  styles.bar,
                  {
                    left: i * (barWidth + 2),
                    top: v >= 0 ? zeroY - h : zeroY,
                    height: v ? Math.max(h, 1) : 0,
                    width: barWidth,
                    backgroundColor: s.color
                  }
                ]}
              />
            );
          })}
        </View>
      );
    }
    return (
      <Pressable
        key={column.key}
        accessibilityRole="button"
        accessibilityLabel={column.label}
        onPress={() => onSelect?.(index)}
        style={[styles.column, { width: columnWidth }]}
      >
        <View style={[styles.plot, { height }, isSelected && styles.selectedColumn, dim && styles.dim]}>{bars}</View>
        <AppText variant="caption" tone={isSelected ? 'default' : 'faint'} numberOfLines={1} style={styles.xLabel}>
          {column.label}
        </AppText>
      </Pressable>
    );
  };

  return (
    <View onLayout={(event: LayoutChangeEvent) => setWidth(event.nativeEvent.layout.width)} style={styles.chart}>
      <Axis ticks={ticks} y={y} height={height} />
      <View style={styles.plotArea}>
        {ticks.map((tick) => (
          <View
            key={tick}
            style={[styles.gridLine, tick === 0 && styles.zeroLine, { top: y(tick) }]}
          />
        ))}
        {width ? (
          <ScrollView
            horizontal
            showsHorizontalScrollIndicator={false}
            contentContainerStyle={{ width: Math.max(contentWidth, plotWidth) }}
            ref={scrollRef}
            // start at the latest month; only on first layout so a tap doesn't jump
            onContentSizeChange={() => {
              if (scrolled.current || contentWidth <= plotWidth) return;
              scrolled.current = true;
              scrollRef.current?.scrollToEnd({ animated: false });
            }}
          >
            {columns.map(renderColumn)}
          </ScrollView>
        ) : null}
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
  gridLine: {
    position: 'absolute',
    left: 0,
    right: 0,
    height: StyleSheet.hairlineWidth,
    backgroundColor: chartColors.grid
  },
  zeroLine: {
    backgroundColor: colors.borderLight
  },
  column: {
    alignItems: 'center'
  },
  plot: {
    alignSelf: 'stretch',
    alignItems: 'center',
    borderRadius: radii.sm
  },
  selectedColumn: {
    backgroundColor: chartColors.track
  },
  dim: {
    opacity: 0.55
  },
  group: {
    height: '100%'
  },
  bar: {
    position: 'absolute',
    borderRadius: 3
  },
  xLabel: {
    fontSize: 11,
    marginTop: 4
  }
});
