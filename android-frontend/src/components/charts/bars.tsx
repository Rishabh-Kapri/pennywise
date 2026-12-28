import { StyleSheet, View } from 'react-native';
import { colors } from '../../theme';

/** One stacked horizontal bar, e.g. where the money went. */
export function StackBar({
  segments,
  scale,
  height = 14
}: {
  segments: { key: string; value: number; color: string }[];
  /** the value that fills the whole track */
  scale: number;
  height?: number;
}) {
  return (
    <View style={[styles.stackTrack, { height, borderRadius: height / 2 }]}>
      {segments
        .filter((segment) => segment.value > 0)
        .map((segment) => (
          <View
            key={segment.key}
            style={{ width: `${Math.min((segment.value / (scale || 1)) * 100, 100)}%`, backgroundColor: segment.color }}
          />
        ))}
    </View>
  );
}

/** Thin bar showing a value against the largest row. */
export function RowBar({ value, max, color }: { value: number; max: number; color: string }) {
  const width = max > 0 ? Math.max(0, Math.min(value / max, 1)) * 100 : 0;
  return (
    <View style={styles.rowTrack}>
      <View style={[styles.rowFill, { width: `${width}%`, backgroundColor: color }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  stackTrack: {
    flexDirection: 'row',
    overflow: 'hidden',
    backgroundColor: colors.surfaceStrong,
    gap: 1
  },
  rowTrack: {
    height: 5,
    borderRadius: 3,
    backgroundColor: colors.surfaceStrong,
    overflow: 'hidden'
  },
  rowFill: {
    height: '100%',
    borderRadius: 3
  }
});
