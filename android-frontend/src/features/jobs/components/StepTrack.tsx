import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Animated, {
  cancelAnimation,
  Easing,
  interpolate,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withRepeat,
  withTiming,
  ZoomIn
} from 'react-native-reanimated';
import Svg, { Circle } from 'react-native-svg';
import { Check, Minus, Pause, X, type LucideIcon } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { EASE, Spin } from '../../../components/Motion';
import { colors, radii, spacing } from '../../../theme';
import { stepIcon } from '../icons';
import type { MessageStep, StepState } from '../jobTree';

const NODE = 32;
const TOP = 8;

const STATE_WORDS: Record<StepState, string> = {
  done: 'done',
  running: 'running',
  queued: 'waiting to run',
  retrying: 'trying again',
  failed: 'failed',
  stopped: 'stopped here',
  skipped: 'skipped',
  pending: 'not run'
};

const WORKING: StepState[] = ['running', 'retrying'];

function look(state: StepState): { color: string; back: string; mark?: LucideIcon } {
  switch (state) {
    case 'done':
      return { color: colors.primary, back: colors.primaryMuted, mark: Check };
    case 'running':
      return { color: colors.primary, back: colors.surfaceStrong };
    case 'retrying':
      return { color: colors.warning, back: colors.surfaceStrong };
    case 'failed':
      return { color: colors.danger, back: colors.dangerMuted, mark: X };
    case 'stopped':
      return { color: colors.warning, back: colors.warningMuted, mark: Pause };
    case 'skipped':
      return { color: colors.faint, back: colors.surfaceStrong, mark: Minus };
    default:
      return { color: colors.faint, back: colors.surfaceStrong };
  }
}

/** The arc that turns around a step while it works. */
function Ring({ color }: { color: string }) {
  const r = NODE / 2 - 1;
  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="none">
      <Spin>
        <Svg width={NODE} height={NODE}>
          <Circle cx={NODE / 2} cy={NODE / 2} r={r} fill="none" stroke={color} strokeWidth={2} strokeLinecap="round" strokeDasharray={`${r * 2} ${r * 5}`} />
        </Svg>
      </Spin>
    </View>
  );
}

function Node({ step, index }: { step: MessageStep; index: number }) {
  const { color, back, mark: Mark } = look(step.state);
  const Icon = stepIcon(step.label);
  return (
    // Its state is its key, so a step that moves on pops in again.
    <Animated.View key={step.state} entering={ZoomIn.delay(index * 50).duration(220).easing(EASE)} style={styles.nodeBack}>
      <View style={[styles.node, { backgroundColor: back }]}>
        <Icon size={16} color={color} />
        {WORKING.includes(step.state) ? <Ring color={color} /> : null}
      </View>
      {Mark ? (
        <View style={[styles.mark, { backgroundColor: step.state === 'done' ? colors.success : color }]}>
          <Mark size={9} color={colors.surface} strokeWidth={4} />
        </View>
      ) : null}
    </Animated.View>
  );
}

/** A light that runs from the working step towards the next one. */
function Comet({ left, width }: { left: number; width: number }) {
  const run = useSharedValue(0);
  const still = useReducedMotion();
  useEffect(() => {
    if (still) return;
    run.value = withRepeat(withTiming(1, { duration: 1100, easing: Easing.in(Easing.quad) }), -1);
    return () => cancelAnimation(run);
  }, [run, still]);
  const style = useAnimatedStyle(() => ({
    opacity: interpolate(run.value, [0, 0.2, 0.8, 1], [0, 1, 1, 0]),
    transform: [{ translateX: run.value * Math.max(0, width - 12) }]
  }));
  return <Animated.View style={[styles.comet, { left }, style]} />;
}

/**
 * A pipeline's steps on one line, which fills as far as the work has got.
 * With `onSelect`, a tap shows what was known by that step.
 */
export function StepTrack({ steps, selected, onSelect }: { steps: MessageStep[]; selected?: number; onSelect?: (index: number) => void }) {
  const [width, setWidth] = useState(0);
  const each = width / steps.length;
  const reached = steps.reduce((last, step, i) => (['pending', 'queued'].includes(step.state) ? last : i), 0);
  const working = steps.findIndex((step) => WORKING.includes(step.state));

  const fill = useSharedValue(0);
  const spot = useSharedValue(selected ?? 0);
  useEffect(() => {
    fill.value = withTiming(reached, { duration: 600, easing: EASE });
  }, [fill, reached]);
  useEffect(() => {
    if (selected !== undefined) spot.value = withTiming(selected, { duration: 240, easing: EASE });
  }, [spot, selected]);
  const fillStyle = useAnimatedStyle(() => ({ width: fill.value * each }));
  const spotStyle = useAnimatedStyle(() => ({ width: each, transform: [{ translateX: spot.value * each }] }));

  return (
    <View style={styles.track} onLayout={(event) => setWidth(event.nativeEvent.layout.width)}>
      {width > 0 ? (
        <>
          {selected === undefined ? null : <Animated.View style={[styles.spot, spotStyle]} />}
          <View style={[styles.rail, { left: each / 2, right: each / 2 }]}>
            <Animated.View style={[styles.fill, fillStyle]} />
          </View>
          {working >= 0 && working < steps.length - 1 ? <Comet left={each * (working + 0.5) + NODE / 2} width={each - NODE} /> : null}
        </>
      ) : null}
      {steps.map((step, index) => {
        const words = (
          <>
            <Node step={step} index={index} />
            <AppText
              numberOfLines={1}
              style={[styles.label, { color: ['failed', 'stopped', 'retrying'].includes(step.state) ? look(step.state).color : ['done', 'running'].includes(step.state) ? colors.text : colors.faint }]}
            >
              {step.label}
            </AppText>
          </>
        );
        const label = `${step.label}, ${STATE_WORDS[step.state]}`;
        return onSelect ? (
          <Pressable
            key={step.label}
            accessibilityRole="tab"
            accessibilityLabel={label}
            accessibilityState={{ selected: selected === index }}
            disabled={!step.job && step.state !== 'skipped'}
            style={styles.step}
            onPress={() => onSelect(index)}
          >
            {words}
          </Pressable>
        ) : (
          <View key={step.label} accessible accessibilityLabel={label} style={styles.step}>
            {words}
          </View>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  track: { flexDirection: 'row' },
  spot: { position: 'absolute', top: 0, bottom: 0, left: 0, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  rail: { position: 'absolute', top: TOP + NODE / 2 - 1, height: 2, borderRadius: 1, backgroundColor: colors.surfaceTertiary },
  fill: { height: 2, borderRadius: 1, backgroundColor: colors.primary },
  comet: { position: 'absolute', top: TOP + NODE / 2 - 1.5, width: 12, height: 3, borderRadius: 2, backgroundColor: colors.primaryLight },
  step: { flex: 1, minWidth: 0, alignItems: 'center', gap: 6, paddingTop: TOP, paddingBottom: spacing.sm },
  // Opaque, so the line doesn't show through a tinted node.
  nodeBack: { borderRadius: NODE / 2, backgroundColor: colors.surface },
  node: { width: NODE, height: NODE, borderRadius: NODE / 2, alignItems: 'center', justifyContent: 'center' },
  mark: { position: 'absolute', right: -3, bottom: -3, width: 15, height: 15, borderRadius: 8, borderWidth: 1.5, borderColor: colors.surface, alignItems: 'center', justifyContent: 'center' },
  label: { fontSize: 11, lineHeight: 14 }
});
