import { StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../AppText';
import { spacing } from '../../theme';

export function Legend({ items }: { items: { label: string; color: string; value?: string }[] }) {
  return (
    <View style={styles.legend}>
      {items.map((item) => (
        <View key={item.label} style={styles.legendItem}>
          <View style={[styles.swatch, { backgroundColor: item.color }]} />
          <Caption numberOfLines={1}>
            {item.label}
            {item.value ? (
              <AppText variant="caption" weight="semibold">
                {` ${item.value}`}
              </AppText>
            ) : null}
          </Caption>
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  legend: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.md
  },
  legendItem: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    maxWidth: '100%'
  },
  swatch: {
    width: 9,
    height: 9,
    borderRadius: 3
  }
});
