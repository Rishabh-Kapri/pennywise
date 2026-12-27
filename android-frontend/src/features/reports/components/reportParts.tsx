import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { Info } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { colors, radii, spacing } from '../../../theme';

export function Empty({ children }: { children: ReactNode }) {
  return (
    <Card style={styles.empty}>
      <AppText muted style={layout.textCenter}>
        {children}
      </AppText>
    </Card>
  );
}

export function Section({ title, right, children }: { title: string; right?: ReactNode; children: ReactNode }) {
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText variant="heading" style={layout.grow}>
          {title}
        </AppText>
        {right}
      </View>
      {children}
    </Card>
  );
}

export function Note({ children }: { children: ReactNode }) {
  return (
    <View style={styles.note}>
      <Info size={16} color={colors.muted} />
      <View style={layout.grow}>{children}</View>
    </View>
  );
}

/** Line items for one selected month under a chart. */
export function MonthDetail({
  title,
  rows,
  footer
}: {
  title: string;
  rows: { label: string; color?: string; value: string }[];
  footer?: string;
}) {
  return (
    <View style={styles.detail}>
      <AppText variant="caption" weight="semibold">
        {title}
      </AppText>
      {rows.map((row) => (
        <View key={row.label} style={layout.rowSm}>
          {row.color ? <Dot color={row.color} /> : null}
          <Caption style={layout.grow} numberOfLines={1}>
            {row.label}
          </Caption>
          <AppText variant="caption" weight="semibold" tabular>
            {row.value}
          </AppText>
        </View>
      ))}
      {footer ? (
        <AppText variant="caption" tone="faint">
          {footer}
        </AppText>
      ) : null}
    </View>
  );
}

export function Dot({ color }: { color: string }) {
  return <View style={[styles.dot, { backgroundColor: color }]} />;
}

const styles = StyleSheet.create({
  empty: {
    paddingVertical: spacing.xxl
  },
  note: {
    flexDirection: 'row',
    gap: spacing.sm,
    padding: spacing.lg,
    borderRadius: radii.lg,
    backgroundColor: colors.surface
  },
  detail: {
    gap: spacing.xs,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  dot: {
    width: 9,
    height: 9,
    borderRadius: 3
  }
});
