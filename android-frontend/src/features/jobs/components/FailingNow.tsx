import { Pressable, StyleSheet, View } from 'react-native';
import { Unplug, X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { formatAgo, plural } from '../jobText';
import type { JobList } from '../types';

/** Every error code failing right now; pressing one shows only its jobs. */
export function FailingNow({
  failures,
  errorCode,
  onFilter
}: {
  failures: JobList['failures'];
  errorCode: string;
  onFilter: (code: string) => void;
}) {
  return (
    <View style={layout.gapSm}>
      <Caption weight="medium">Failing now</Caption>
      {failures.map((failure) => {
        const on = errorCode === failure.code;
        return (
          <Pressable
            key={failure.code}
            accessibilityRole="button"
            accessibilityState={{ selected: on }}
            style={[styles.failure, on && styles.failureOn]}
            onPress={() => onFilter(on ? '' : failure.code)}
          >
            <Unplug size={16} color={colors.danger} />
            <AppText variant="caption" tone="danger" numberOfLines={1} style={layout.grow}>{failure.code}</AppText>
            <Caption>{plural(failure.count, 'job', 'jobs')} · {formatAgo(failure.lastSeen)}</Caption>
            {on ? <X size={14} color={colors.danger} /> : null}
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  failure: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: 'transparent',
    backgroundColor: colors.surface
  },
  failureOn: { borderColor: colors.danger }
});
