import { useCallback, useEffect, useRef, useState, type PropsWithChildren, type ReactNode } from 'react';
import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import Animated, {
  cancelAnimation,
  Easing,
  FadeInDown,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withRepeat,
  withTiming
} from 'react-native-reanimated';
import { scheduleOnRN } from 'react-native-worklets';
import { ChevronRight, LoaderCircle } from 'lucide-react-native';
import { colors } from '../theme';

// The app's small movements. Everything runs on the UI thread, and Reanimated
// skips it all when the phone asks for reduced motion.
//
// Don't use Reanimated's `exiting` or `layout` animations: they take views away
// while Android draws them, which crashed the app. Fold what leaves instead,
// with `useLingering` to keep it around for that long.

export const EASE = Easing.bezier(0.2, 0.8, 0.2, 1);
const FOLD = { duration: 260, easing: EASE };

/** Opens and closes its children by height, so what's below slides with them. */
export function Fold({ open, children }: PropsWithChildren<{ open: boolean }>) {
  const [mounted, setMounted] = useState(open);
  // At rest it's a plain view, so its content can grow and shrink by itself.
  const [resting, setResting] = useState(true);
  const height = useSharedValue(0);
  const progress = useSharedValue(open ? 1 : 0);
  const free = useSharedValue(true);
  const shown = useRef(open);

  const finish = useCallback(
    (opened: boolean) => {
      free.value = true;
      setResting(true);
      setMounted(opened);
    },
    [free]
  );

  useEffect(() => {
    if (shown.current === open) return;
    shown.current = open;
    free.value = false;
    setResting(false);
    if (open) setMounted(true);
    progress.value = withTiming(open ? 1 : 0, FOLD, (done) => {
      if (done) scheduleOnRN(finish, open);
    });
  }, [open, progress, free, finish]);

  // Written out at rest too: taking the style off would leave its last height behind.
  const clip = useAnimatedStyle(() =>
    free.value ? { height: 'auto', opacity: 1 } : { height: progress.value * height.value, opacity: progress.value }
  );
  if (!mounted) return null;
  return (
    <Animated.View style={[styles.clip, clip]}>
      <View
        style={resting ? null : styles.measured}
        onLayout={(event) => {
          height.value = event.nativeEvent.layout.height;
        }}
      >
        {children}
      </View>
    </Animated.View>
  );
}

/** The list, with what was just taken off it kept in place for as long as a Fold takes to close. */
export function useLingering<T>(items: T[], idOf: (item: T) => string): { item: T; gone: boolean }[] {
  const [, redraw] = useState(0);
  const before = useRef<{ item: T; goneAt?: number }[]>([]);
  const now = Date.now();
  const left = new Set(items.map(idOf));
  const merged: { item: T; goneAt?: number }[] = items.map((item) => ({ item }));
  before.current.forEach((entry, index) => {
    if (left.has(idOf(entry.item))) return;
    const goneAt = entry.goneAt ?? now;
    if (now - goneAt < FOLD.duration + 40) merged.splice(Math.min(index, merged.length), 0, { item: entry.item, goneAt });
  });
  before.current = merged;
  const leaving = merged.some((entry) => entry.goneAt !== undefined);
  useEffect(() => {
    if (!leaving) return;
    const timer = setTimeout(() => redraw((n) => n + 1), FOLD.duration + 60);
    return () => clearTimeout(timer);
  });
  return merged.map(({ item, goneAt }) => ({ item, gone: goneAt !== undefined }));
}

/** An arrow that turns down while what it opens is open. */
export function Caret({ open, size = 16 }: { open: boolean; size?: number }) {
  const turn = useSharedValue(open ? 1 : 0);
  useEffect(() => {
    turn.value = withTiming(open ? 1 : 0, FOLD);
  }, [open, turn]);
  const style = useAnimatedStyle(() => ({ transform: [{ rotate: `${turn.value * 90}deg` }] }));
  return (
    <Animated.View style={style}>
      <ChevronRight size={size} color={colors.faint} />
    </Animated.View>
  );
}

/** Turns its child round and round. */
export function Spin({ children }: { children: ReactNode }) {
  const turn = useSharedValue(0);
  const still = useReducedMotion();
  useEffect(() => {
    if (still) return;
    turn.value = withRepeat(withTiming(1, { duration: 1000, easing: Easing.linear }), -1);
    return () => cancelAnimation(turn);
  }, [turn, still]);
  const style = useAnimatedStyle(() => ({ transform: [{ rotate: `${turn.value * 360}deg` }] }));
  return <Animated.View style={style}>{children}</Animated.View>;
}

export function Spinner({ size = 16, color = colors.primary }: { size?: number; color?: string }) {
  return (
    <Spin>
      <LoaderCircle size={size} color={color} />
    </Spin>
  );
}

/** Rises into place, a beat after the one before it. */
export function Appear({ index = 0, style, children }: PropsWithChildren<{ index?: number; style?: StyleProp<ViewStyle> }>) {
  return (
    <Animated.View style={style} entering={FadeInDown.delay(Math.min(index, 8) * 45).duration(280).easing(EASE)}>
      {children}
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  clip: { overflow: 'hidden' },
  measured: { position: 'absolute', top: 0, left: 0, right: 0 }
});
