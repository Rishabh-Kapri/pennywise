import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Animated, { useAnimatedStyle, withTiming, type SharedValue } from 'react-native-reanimated';
import type { LucideIcon } from 'lucide-react-native';
import { AppText } from './AppText';
import { EASE } from './Motion';
import { colors, radii, spacing } from '../theme';

const PAD = 4;

/**
 * Tabs whose pill slides to the one tapped. `position` belongs to the screen:
 * the tabs are drawn anew inside each view, and the pill goes on from there.
 */
export function SlidingTabs<T extends string>({
  tabs,
  value,
  position,
  onChange
}: {
  tabs: { id: T; label: string; icon: LucideIcon; count?: number }[];
  value: T;
  position: SharedValue<number>;
  onChange: (value: T) => void;
}) {
  const [width, setWidth] = useState(0);
  const each = Math.max(0, width - PAD * 2) / tabs.length;
  const pill = useAnimatedStyle(() => ({ width: each, transform: [{ translateX: position.value * each }] }));
  return (
    <View style={styles.tabs} accessibilityRole="tablist" onLayout={(event) => setWidth(event.nativeEvent.layout.width)}>
      {width > 0 ? <Animated.View style={[styles.pill, pill]} /> : null}
      {tabs.map(({ id, label, icon: Icon, count = 0 }, index) => {
        const on = id === value;
        return (
          <Pressable
            key={id}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            accessibilityLabel={count > 0 ? `${label}, ${count}` : label}
            style={styles.tab}
            onPress={() => {
              position.value = withTiming(index, { duration: 260, easing: EASE });
              onChange(id);
            }}
          >
            <Icon size={15} color={on ? colors.text : colors.muted} />
            <AppText variant="caption" weight="medium" muted={!on} numberOfLines={1}>
              {label}
            </AppText>
            {count > 0 ? (
              <View style={styles.count}>
                <AppText variant="caption" weight="medium" tabular style={styles.countText}>
                  {count > 99 ? '99+' : count}
                </AppText>
              </View>
            ) : null}
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  tabs: { flexDirection: 'row', padding: PAD, borderRadius: radii.full, backgroundColor: colors.surface },
  pill: { position: 'absolute', top: PAD, bottom: PAD, left: PAD, borderRadius: radii.full, backgroundColor: colors.surfaceTertiary },
  tab: { flex: 1, flexDirection: 'row', minHeight: 40, alignItems: 'center', justifyContent: 'center', gap: 6, paddingHorizontal: spacing.xs },
  count: { minWidth: 18, height: 18, paddingHorizontal: 5, borderRadius: 9, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.warningMuted },
  countText: { color: colors.warning, fontSize: 11, lineHeight: 14 }
});
