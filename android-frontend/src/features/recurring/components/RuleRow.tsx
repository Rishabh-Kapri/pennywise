import { useCanEdit } from '../../sharing/useCanEdit';
import { Pressable, StyleSheet, View } from 'react-native';
import { Pause, Pencil, Play, Trash2 } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { CircleButton } from '../../../components/Blocks';
import { colors, radii, spacing } from '../../../theme';
import { confirmDestructive } from '../../../utils/confirm';
import { formatCurrency, formatShortDate } from '../../../utils/date';
import { deleteRecurringTransaction, updateRecurringTransaction } from '../store/recurringSlice';
import { describeSchedule, type RecurringTransaction } from '../types';
import { isDue, isFinished, toDraft, toForm } from '../ruleForm';

export function RuleRow({
  rule,
  today,
  divider,
  onEdit
}: {
  rule: RecurringTransaction;
  today: string;
  divider: boolean;
  onEdit: () => void;
}) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const due = isDue(rule, today);
  const finished = isFinished(rule);

  const togglePaused = () =>
    void dispatch(updateRecurringTransaction({ id: rule.id, draft: toDraft({ ...toForm(rule), paused: !rule.paused }) }));

  const confirmDelete = () =>
    confirmDestructive(
      `Delete ${rule.name}?`,
      'Transactions it already created stay.',
      'Delete',
      () => void dispatch(deleteRecurringTransaction(rule.id)),
      'Keep'
    );

  return (
    <Pressable
      disabled={!canEdit}
      onPress={onEdit}
      android_ripple={{ color: colors.surfaceStrong }}
      style={[styles.rule, divider && layout.dividerTop, (rule.paused || finished) && styles.paused]}
    >
      <View style={styles.ruleTop}>
        <View style={layout.grow}>
          <View style={layout.rowSm}>
            <AppText weight="medium" numberOfLines={1} style={layout.shrink}>
              {rule.name}
            </AppText>
            {finished ? <Badge label="Finished" tone="muted" /> : null}
            {rule.paused && !finished ? <Badge label="Paused" tone="muted" /> : null}
            {due ? <Badge label="Due" tone="warning" /> : null}
          </View>
          <Caption numberOfLines={1}>
            {describeSchedule(rule.frequency, rule.intervalCount)}
            {finished ? '' : ` · next ${formatShortDate(rule.nextDate)}`}
            {rule.endDate ? ` · until ${formatShortDate(rule.endDate)}` : ''}
          </Caption>
          <AppText variant="caption" tone="faint" numberOfLines={1}>
            {[rule.payeeName ?? 'No payee', rule.categoryName ?? 'Uncategorized', rule.accountName, rule.mode === 'track' ? 'waits for the payment' : null].filter(Boolean).join(' · ')}
          </AppText>
        </View>
        <AppText weight="semibold" tabular tone={rule.amount > 0 ? 'success' : undefined}>
          {rule.amount > 0 ? '+' : '−'}
          {formatCurrency(Math.abs(rule.amount))}
        </AppText>
      </View>
      {canEdit && <View style={styles.ruleActions}>
        {!finished && <CircleButton label={rule.paused ? 'Resume rule' : 'Pause rule'} onPress={togglePaused}>
          {rule.paused ? <Play size={15} color={colors.text} /> : <Pause size={15} color={colors.text} />}
        </CircleButton>}
        <CircleButton label="Edit rule" onPress={onEdit}>
          <Pencil size={15} color={colors.text} />
        </CircleButton>
        <CircleButton label="Delete rule" onPress={confirmDelete}>
          <Trash2 size={15} color={colors.danger} />
        </CircleButton>
      </View>}
    </Pressable>
  );
}

function Badge({ label, tone }: { label: string; tone: 'muted' | 'warning' }) {
  return (
    <View style={[styles.badge, tone === 'warning' ? layout.tintWarning : layout.tintStrong]}>
      <AppText
        variant="caption"
        weight="semibold"
        style={tone === 'warning' ? layout.textWarning : undefined}
        muted={tone === 'muted'}
      >
        {label}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  rule: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  },
  paused: {
    opacity: 0.6
  },
  ruleTop: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.md
  },
  ruleActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.sm
  },
  badge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 1,
    borderRadius: radii.full
  }
});
