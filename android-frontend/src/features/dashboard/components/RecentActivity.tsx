import { useMemo, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ArrowDownLeft, ArrowLeftRight, Sparkles } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { SectionHead } from '../../../components/Blocks';
import { Segmented } from '../../../components/charts';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { colors, radii, spacing } from '../../../theme';
import { formatRelativeDay, todayKey } from '../../../utils/date';
import { TransactionLine } from '../../transactions/components/TransactionLine';
import { categoryLabel } from '../../transactions/split';
import type { Transaction } from '../../transactions/types';
import { selectNeedsReviewCount } from '../store/dashboardSlice';

function ActivityCard({ txn, today }: { txn: Transaction; today: string }) {
  const inflowCategoryId = useAppSelector((state) => state.budgets.selectedBudget?.metadata?.inflowCategoryId);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const net = (txn.inflow ?? 0) - (txn.outflow ?? 0);
  const transfer = Boolean(txn.transferAccountId);
  const income = !transfer && inflowCategoryId && txn.categoryId === inflowCategoryId;
  const other = transfer ? accounts.find((account) => account.id === txn.transferAccountId)?.name : null;
  const title = transfer ? `${net < 0 ? 'To' : 'From'} ${other ?? 'another account'}` : txn.payeeName || 'Unknown payee';
  const detail = transfer ? 'Transfer' : income ? 'Ready to assign' : categoryLabel(txn.categoryName, txn.categoryParts) || 'Uncategorized';
  const review = txn.status === 'UNAPPROVED';
  const icon = transfer ? (
    <ArrowLeftRight size={18} color={colors.muted} />
  ) : income ? (
    <ArrowDownLeft size={18} color={colors.success} />
  ) : (
    <InitialAvatar name={title} size={34} />
  );

  return (
    <View style={styles.txnCard}>
      <TransactionLine icon={icon} radius={13} name={title} detail={txn.accountName} net={net} transfer={transfer}>
        <AppText variant="caption" tone="faint">
          {formatRelativeDay(txn.date, today)}
        </AppText>
      </TransactionLine>
      <View style={styles.txnFoot}>
        <Caption
          numberOfLines={1}
          style={[layout.grow, !transfer && !txn.categoryId ? layout.textWarning : undefined]}
        >
          {detail}
        </Caption>
        <AppText variant="caption" weight="semibold" tone={review ? 'primary' : 'success'}>
          {review ? 'Needs review' : txn.status === 'MANUAL' ? 'Manual' : 'Approved'}
        </AppText>
      </View>
    </View>
  );
}

const FILTERS = [
  { value: 'all', label: 'All' },
  { value: 'out', label: 'Outflow' },
  { value: 'in', label: 'Inflow' }
] as const;
type Filter = (typeof FILTERS)[number]['value'];

const RECENT_LIMIT = 8;

export function RecentActivity({ onSeeAll }: { onSeeAll: () => void }) {
  const activity = useAppSelector((state) => state.dashboard.activity);
  const needsReview = useAppSelector(selectNeedsReviewCount);
  const [filter, setFilter] = useState<Filter>('all');
  const today = todayKey();

  const recent = useMemo(() => {
    const matches = (txn: Transaction) => {
      if (filter === 'all') return true;
      if (txn.transferAccountId) return false;
      return filter === 'in' ? (txn.inflow ?? 0) > 0 : (txn.outflow ?? 0) > 0;
    };
    return activity.filter((t) => t.status !== 'REJECTED' && t.date <= today && matches(t)).slice(0, RECENT_LIMIT);
  }, [activity, filter, today]);

  return (
    <View style={layout.gapSm}>
      <SectionHead title="Recent transactions" onViewAll={onSeeAll} />
      <Card style={styles.card}>
        <View style={layout.rowMd}>
          <Segmented options={FILTERS} value={filter} onChange={setFilter} />
          {needsReview > 0 ? (
            <Pressable style={styles.reviewPill} onPress={onSeeAll}>
              <Sparkles size={12} color={colors.primary} />
              <AppText variant="caption" weight="semibold" tone="primary">
                {needsReview} to review
              </AppText>
            </Pressable>
          ) : null}
        </View>
        {recent.length === 0 ? (
          <AppText variant="caption" tone="faint">
            {filter === 'all' ? 'No transactions yet.' : `No ${filter === 'in' ? 'inflows' : 'outflows'} lately.`}
          </AppText>
        ) : (
          recent.map((txn) => <ActivityCard key={txn.id} txn={txn} today={today} />)
        )}
      </Card>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 10
  },
  reviewPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted,
    paddingHorizontal: spacing.md,
    paddingVertical: 6
  },
  txnCard: {
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.border,
    overflow: 'hidden'
  },
  txnFoot: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: 10,
    paddingVertical: 6
  }
});
