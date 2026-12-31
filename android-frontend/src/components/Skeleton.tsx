import { createContext, useContext, useEffect, type PropsWithChildren } from 'react';
import { StyleSheet, View, type DimensionValue } from 'react-native';
import Animated, {
  cancelAnimation,
  Easing,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withRepeat,
  withTiming,
  type SharedValue
} from 'react-native-reanimated';
import { colors, radii, spacing } from '../theme';
import { Card } from './Card';
import { layout } from './layout';

// Grey shapes of what's loading, so the screen doesn't jump when it arrives.

const Pulse = createContext<SharedValue<number> | null>(null);

/** Breathes every Bone inside it together. */
export function Skeleton({ label, children }: PropsWithChildren<{ label: string }>) {
  const pulse = useSharedValue(1);
  const still = useReducedMotion();
  useEffect(() => {
    if (still) return;
    pulse.value = withRepeat(withTiming(0.45, { duration: 800, easing: Easing.inOut(Easing.quad) }), -1, true);
    return () => cancelAnimation(pulse);
  }, [pulse, still]);
  return (
    <Pulse.Provider value={pulse}>
      <View accessible accessibilityRole="progressbar" accessibilityLabel={label} style={layout.gapMd}>
        {children}
      </View>
    </Pulse.Provider>
  );
}

export function Bone({ width = '100%', height = 12, radius = 6 }: { width?: DimensionValue; height?: number; radius?: number }) {
  const pulse = useContext(Pulse);
  const style = useAnimatedStyle(() => ({ opacity: pulse ? pulse.value : 1 }));
  return <Animated.View style={[styles.bone, { width, height, borderRadius: radius }, style]} />;
}

/** A tile, a title and a line under it. */
export function BoneRow({ wide = '62%' }: { wide?: DimensionValue }) {
  return (
    <View style={styles.row}>
      <Bone width={36} height={36} radius={radii.sm} />
      <View style={styles.words}>
        <Bone width={wide} height={13} />
        <Bone width="38%" height={10} />
      </View>
    </View>
  );
}

const WIDTHS = ['62%', '48%', '70%', '55%'] as const;

/** A list on its way: one card per row, or one card holding them all. */
export function SkeletonList({ label, rows = 4, together = false }: { label: string; rows?: number; together?: boolean }) {
  const bones = Array.from({ length: rows }, (_, i) => <BoneRow key={i} wide={WIDTHS[i % WIDTHS.length]} />);
  return (
    <Skeleton label={label}>
      {together ? <Card style={styles.stack}>{bones}</Card> : bones.map((bone, i) => <Card key={i}>{bone}</Card>)}
    </Skeleton>
  );
}

const styles = StyleSheet.create({
  bone: { backgroundColor: colors.surfaceTertiary },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  words: { flex: 1, gap: spacing.sm },
  stack: { gap: spacing.xl }
});
