import { StyleSheet, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { ProgressBar } from '../../../components/ProgressBar';
import { colors } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import type { GoalProgress } from '../goals/goalProgress';
import { describeProgress, monthYear } from '../goals/goalText';

const STATUS_COLOR = {
  funded: colors.success,
  underfunded: colors.warning,
  overspent: colors.danger,
  snoozed: colors.faint
} as const;

/** How much of this month's need is funded, then of the whole target, and by when. */
export function GoalProgressSummary({ progress }: { progress: GoalProgress }) {
  return (
    <View style={styles.progress}>
      <ProgressBar percent={progress.percent} height={6} color={STATUS_COLOR[progress.status]} />
      <View style={layout.rowSm}>
        <AppText variant="caption" weight="semibold" style={layout.grow}>
          {describeProgress(progress)}
        </AppText>
        {progress.needed > 0 ? (
          <Caption tabular>
            {`${formatCurrency(Math.max(progress.funded, 0))} of ${formatCurrency(progress.needed)}`}
          </Caption>
        ) : null}
      </View>
      {progress.overall ? (
        <Caption>
          {`${formatCurrency(Math.max(progress.overall.funded, 0))} of ${formatCurrency(progress.overall.target)} saved overall`}
        </Caption>
      ) : null}
      {progress.dueMonth ? (
        <Caption>
          {`Due ${monthYear(progress.dueMonth)}${progress.monthsLeft && progress.monthsLeft > 1 ? ` · ${progress.monthsLeft} months left` : ''}`}
        </Caption>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  progress: { gap: 6 }
});
