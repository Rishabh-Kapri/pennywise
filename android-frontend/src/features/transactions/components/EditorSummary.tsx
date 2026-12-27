import { StyleSheet, View } from 'react-native';
import { ArrowLeftRight } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { colors, radii, spacing } from '../../../theme';
import { formatRelativeDay } from '../../../utils/date';
import { categoryLabel } from '../split';
import type { TransactionStatus } from '../types';
import type { TxnDraft } from '../transactionDraft';
import type { DraftOptions } from '../hooks/useDraftOptions';

function statusLabel(status?: TransactionStatus) {
  switch (status) {
    case 'APPROVED':
      return 'Approved';
    case 'REJECTED':
      return 'Rejected';
    case 'UNAPPROVED':
      return 'Needs review';
    case 'MANUAL':
      return 'Manual entry';
    default:
      return null;
  }
}

/** Who, what and when, above the form of a saved transaction. */
export function EditorSummary({ draft, options }: { draft: TxnDraft; options: DraftOptions }) {
  const { accountName, payeeName, categoryName, isTransfer } = options;
  const label = statusLabel(draft.status);
  const category =
    isTransfer && !draft.categoryId ? 'Transfer' : categoryLabel(categoryName, draft.categoryParts) || 'Uncategorized';
  return (
    <View style={styles.summary}>
      <View style={styles.summaryTop}>
        <View style={styles.avatarTile}>
          {isTransfer ? <ArrowLeftRight size={20} color={colors.muted} /> : <InitialAvatar name={payeeName ?? '?'} size={36} />}
        </View>
        {label ? (
          <View style={[styles.statusBadge, draft.status === 'UNAPPROVED' && layout.tintPrimary]}>
            <AppText
              variant="caption"
              weight="semibold"
              tone={draft.status === 'UNAPPROVED' ? 'primary' : draft.status === 'REJECTED' ? 'danger' : 'success'}
            >
              {label}
            </AppText>
          </View>
        ) : null}
      </View>
      <AppText variant="title" numberOfLines={2}>
        {payeeName ?? 'Unknown payee'}
      </AppText>
      <Caption numberOfLines={1}>
        {[category, accountName, formatRelativeDay(draft.date)].filter(Boolean).join(' · ')}
      </Caption>
    </View>
  );
}

const styles = StyleSheet.create({
  summary: {
    gap: 2
  },
  summaryTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: spacing.sm
  },
  avatarTile: {
    width: 48,
    height: 48,
    borderRadius: 14,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1,
    borderColor: colors.border
  },
  statusBadge: {
    borderRadius: radii.full,
    backgroundColor: colors.successMuted,
    paddingHorizontal: spacing.md,
    paddingVertical: 4
  }
});
