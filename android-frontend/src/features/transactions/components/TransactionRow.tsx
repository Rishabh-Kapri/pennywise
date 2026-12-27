import { useCanEdit } from '../../sharing/useCanEdit';
import { memo } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ArrowLeftRight, Check } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { formatCurrency, formatSignedCurrency } from '../../../utils/date';
import { colors, radii, spacing } from '../../../theme';
import type { Tag } from '../../tags/types';
import { amountIn } from '../amount';
import { categoryLabel } from '../split';
import type { Transaction } from '../types';
import { TransactionStatus } from '../types';

function TagChips({ tagIds, tags }: { tagIds: string[]; tags: Tag[] }) {
  const matched = tagIds.map((id) => tags.find((tag) => tag.id === id)).filter((tag): tag is Tag => Boolean(tag));
  if (!matched.length) return null;

  return (
    <View style={styles.tagRow}>
      {matched.map((tag) => (
        <View key={tag.id} style={styles.tagChip}>
          <View style={[styles.tagDot, { backgroundColor: tag.color || colors.primary }]} />
          <AppText variant="caption" muted numberOfLines={1}>
            {tag.name}
          </AppText>
        </View>
      ))}
    </View>
  );
}

function statusText(status?: TransactionStatus): { label: string; tone: 'success' | 'faint' | 'danger' } | null {
  switch (status) {
    case TransactionStatus.APPROVED:
      return { label: 'Approved', tone: 'success' };
    case TransactionStatus.MANUAL:
      return { label: 'Manual entry', tone: 'faint' };
    case TransactionStatus.REJECTED:
      return { label: 'Rejected', tone: 'danger' };
    default:
      return null;
  }
}

/**
 * One transaction as a card: payee and amount on top, category and status in a
 * footer strip. Memoized, with callbacks that take the row, so typing in the
 * search box or loading a page only draws the rows that changed.
 */
export const TransactionRow = memo(function TransactionRow({
  txn,
  tags,
  categoryIds,
  onPress,
  onApprove
}: {
  txn: Transaction;
  tags: Tag[];
  /** The category filter: a split payment shows its share of these. */
  categoryIds?: string[];
  onPress: (txn: Transaction) => void;
  onApprove: (txn: Transaction) => void;
}) {
  const { net: amount, whole } = amountIn(txn, categoryIds);
  const transfer = Boolean(txn.transferAccountId);
  const canEdit = useCanEdit();
  const unapproved = txn.status === TransactionStatus.UNAPPROVED;
  const uncategorized = !txn.categoryId && !transfer;
  const name = txn.payeeName || 'Unknown payee';
  const status = statusText(txn.status);

  return (
    <Pressable style={({ pressed }) => [styles.txnCard, pressed && styles.rowPressed]} onPress={() => onPress(txn)}>
      <View style={styles.txnTop}>
        <View style={styles.txnTile}>
          {transfer ? <ArrowLeftRight size={18} color={colors.muted} /> : <InitialAvatar name={name} size={32} />}
        </View>
        <View style={styles.txnMain}>
          <AppText weight="semibold" numberOfLines={1}>
            {name}
          </AppText>
          <AppText variant="caption" muted numberOfLines={1}>
            {txn.note ? `${txn.accountName} · ${txn.note}` : txn.accountName}
          </AppText>
          <TagChips tagIds={txn.tagIds ?? []} tags={tags} />
        </View>
        <View style={styles.txnAmount}>
          <AppText weight="bold" tone={amount > 0 && !transfer ? 'success' : 'default'} tabular>
            {formatSignedCurrency(amount, !transfer)}
          </AppText>
          {whole !== undefined ? (
            <AppText variant="caption" muted tabular>
              {`of ${formatCurrency(Math.abs(whole))}`}
            </AppText>
          ) : null}
        </View>
      </View>
      <View style={styles.txnFoot}>
        <AppText variant="caption" muted numberOfLines={1} style={[styles.txnMain, uncategorized && styles.warnText]}>
          {transfer ? 'Transfer' : categoryLabel(txn.categoryName, txn.categoryParts) || 'Uncategorized'}
        </AppText>
        {canEdit && unapproved ? (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Approve"
            hitSlop={8}
            style={({ pressed }) => [styles.approveButton, pressed && styles.pressed]}
            onPress={() => onApprove(txn)}
          >
            <Check size={12} color={colors.success} />
            <AppText variant="caption" weight="semibold" tone="success">
              Approve
            </AppText>
          </Pressable>
        ) : status ? (
          <AppText variant="caption" weight="semibold" tone={status.tone}>
            {status.label}
          </AppText>
        ) : null}
      </View>
    </Pressable>
  );
});

const styles = StyleSheet.create({
  pressed: {
    opacity: 0.7
  },
  txnCard: {
    backgroundColor: colors.surface,
    borderRadius: radii.lg,
    marginBottom: spacing.sm,
    overflow: 'hidden'
  },
  rowPressed: {
    opacity: 0.85
  },
  txnTop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: 12,
    paddingVertical: 10
  },
  txnTile: {
    width: 40,
    height: 40,
    borderRadius: 12,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  txnMain: {
    flex: 1,
    minWidth: 0,
    gap: 1
  },
  txnAmount: {
    alignItems: 'flex-end'
  },
  txnFoot: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 32,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: 12,
    paddingVertical: 6
  },
  warnText: {
    color: colors.warning
  },
  approveButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    borderRadius: radii.full,
    backgroundColor: colors.successMuted,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 3
  },
  tagRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.xs,
    marginTop: 3
  },
  tagChip: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    borderWidth: 1,
    borderColor: colors.border,
    borderRadius: radii.full,
    paddingHorizontal: spacing.sm,
    paddingVertical: 1
  },
  tagDot: {
    width: 7,
    height: 7,
    borderRadius: 4
  }
});
