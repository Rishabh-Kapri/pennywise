import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Animated, {
  cancelAnimation,
  Easing,
  FadeInDown,
  useAnimatedStyle,
  useSharedValue,
  withRepeat,
  withTiming
} from 'react-native-reanimated';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { EASE } from '../../../components/Motion';
import { colors } from '../../../theme';
import { progressText, rowTitle } from '../jobText';
import { currentStep, isMessageRow, isReceiptRow, isStatementRow, messageSteps, rowJobs, shortSteps, type JobRow, type JobRun } from '../jobTree';
import { StepTrack } from './StepTrack';

/** Fills to `share` (0 to 1). Without one, a light sweeps: there's no knowing how long. */
function Bar({ share }: { share?: number }) {
  const [width, setWidth] = useState(0);
  const at = useSharedValue(0);
  const sweeping = share === undefined;
  useEffect(() => {
    if (sweeping) {
      at.value = 0;
      at.value = withRepeat(withTiming(1, { duration: 1300, easing: Easing.inOut(Easing.quad) }), -1);
      return () => cancelAnimation(at);
    }
    at.value = withTiming(share, { duration: 600, easing: EASE });
  }, [at, share, sweeping]);
  const style = useAnimatedStyle(() =>
    sweeping
      ? { width: width * 0.35, transform: [{ translateX: (at.value * 1.35 - 0.35) * width }] }
      : { width: width * at.value, transform: [{ translateX: 0 }] }
  );
  return (
    <View
      style={styles.bar}
      accessibilityRole="progressbar"
      accessibilityValue={sweeping ? undefined : { min: 0, max: 100, now: Math.round(share * 100) }}
      onLayout={(event) => setWidth(event.nativeEvent.layout.width)}
    >
      <Animated.View style={[styles.fill, style]} />
    </View>
  );
}

/** How far a running job has got, and the message it's on, with its steps filling in. */
export function RunProgress({ run, current }: { run: JobRun; current?: JobRow }) {
  const many = run.kind === 'mailbox' || run.emailCount > 1;
  const reading = run.root.progress;
  const live = current && progressText(rowJobs(current).find((job) => job.status === 'running')?.progress);
  const doing = current ? currentStep(rowJobs(current)) : run.doing;
  const share = run.reading ? (reading?.total ? (reading.current ?? 0) / reading.total : undefined) : run.emailCount ? run.finished / run.emailCount : undefined;
  const steps = !current ? [] : isMessageRow(current) ? messageSteps(current) : isStatementRow(current) || isReceiptRow(current) ? shortSteps(current) : [];
  return (
    <View style={layout.gapSm}>
      <View style={layout.rowBetween}>
        <AppText variant="caption" weight="medium" tabular>
          {!many ? (live ?? (doing ? `${doing}…` : 'Waiting…')) : run.reading ? (progressText(reading) ?? 'Reading the mailbox') : `${run.finished} of ${run.emailCount}`}
        </AppText>
        {many && !run.reading ? <Caption numberOfLines={1} style={layout.shrink}>{live ?? (doing ? `${doing}…` : 'Waiting…')}</Caption> : null}
      </View>
      {many ? <Bar share={share} /> : null}
      {current && steps.length > 0 ? (
        <Animated.View key={current.jobs[0].id} entering={FadeInDown.duration(260)}>
          {many ? <Caption numberOfLines={1}>{rowTitle(current)}</Caption> : null}
          <StepTrack steps={steps} />
        </Animated.View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { height: 5, borderRadius: 3, overflow: 'hidden', backgroundColor: colors.surfaceTertiary },
  fill: { height: '100%', borderRadius: 3, backgroundColor: colors.primary }
});
