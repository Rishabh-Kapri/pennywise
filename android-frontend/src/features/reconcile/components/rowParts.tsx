import { layout } from '../../../components/layout';
import { Alert, Pressable, StyleSheet, View } from 'react-native';
import { FileSearch } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { signedMoney } from '../statementIdentity';
import type { StatementRow } from '../types';
import { errorText } from '../../../utils/errors';

/** The shape every row of a statement has, whichever list it is in. */
export const rowStyles = StyleSheet.create({
  pressed: { opacity: 0.75 },
  rowCard: { padding: spacing.md, gap: spacing.md },
  rowTop: { flexDirection: 'row', alignItems: 'flex-start', gap: spacing.md },
  badges: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.xs,
    marginTop: spacing.xs
  },
  amountCol: { alignItems: 'flex-end', gap: spacing.sm },
  input: {
    minHeight: 42,
    paddingHorizontal: spacing.md,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    fontSize: 14
  }
});

export const points = (value: number) => new Intl.NumberFormat('en-IN').format(value);

export function Amount({ value, strong }: { value: number; strong?: boolean }) {
  return (
    <AppText tabular weight={strong ? 'semibold' : 'medium'} tone={value < 0 ? 'default' : 'success'}>
      {signedMoney(value)}
    </AppText>
  );
}

/** "p. 3": opens the PDF beside the rows at the page this row was read from. */
export function PageButton({ row, onShowPage }: { row: StatementRow; onShowPage?: (page: number) => void }) {
  if (!onShowPage || !row.page) return null;
  return (
    <Pressable
      accessibilityLabel={`Show page ${row.page} of the PDF`}
      hitSlop={8}
      style={({ pressed }) => [styles.pageButton, pressed && rowStyles.pressed]}
      onPress={() => onShowPage(row.page as number)}
    >
      <FileSearch size={12} color={colors.primary} />
      <AppText variant="caption" tone="primary" style={styles.badgeText}>
        p. {row.page}
      </AppText>
    </Pressable>
  );
}

/** "+12 pts", or "−40 pts" for points taken back (a refund, a redemption). */
export function PointsBadge({ row }: { row: StatementRow }) {
  if (!row.rewardPoints) return null;
  const n = row.rewardPoints;
  return <Badge>{`${n > 0 ? '+' : '−'}${points(Math.abs(n))} pts`}</Badge>;
}

/** "not an EMI · Undo" on a row the user moved out of Covered by EMI. */
export function NotEMIUndo({
  row,
  onSetEMI
}: {
  row: StatementRow;
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
}) {
  if (row.emiOverride !== false) return null;
  return (
    <Pressable
      accessibilityLabel="Undo not an EMI"
      hitSlop={8}
      style={({ pressed }) => [styles.pageButton, pressed && rowStyles.pressed]}
      onPress={() => {
        onSetEMI(row.id, null).catch((err: unknown) =>
          Alert.alert("Couldn't undo", errorText(err, String(err)))
        );
      }}
    >
      <AppText variant="caption" tone="primary" style={styles.badgeText}>
        not an EMI · Undo
      </AppText>
    </Pressable>
  );
}

export function Badge({ children, tone = 'muted' }: { children: string; tone?: 'muted' | 'warning' }) {
  return (
    <View style={[styles.badge, tone === 'warning' && layout.tintWarning]}>
      <AppText variant="caption" tone={tone === 'warning' ? 'default' : 'muted'} style={styles.badgeText}>
        {children}
      </AppText>
    </View>
  );
}

export function Empty({ title, body }: { title: string; body: string }) {
  return (
    <View style={styles.empty}>
      <AppText weight="semibold">{title}</AppText>
      <Caption style={layout.textCenter}>{body}</Caption>
    </View>
  );
}

const styles = StyleSheet.create({
  empty: { alignItems: 'center', gap: spacing.xs, paddingVertical: spacing.xl },
  badge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  badgeText: { fontSize: 12 },
  pageButton: {
    flexDirection: 'row',
    alignItems: 'center',
    alignSelf: 'flex-start',
    gap: 4,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted
  }
});
