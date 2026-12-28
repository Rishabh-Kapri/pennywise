import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { FileText } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency, formatDayMonthYear } from '../../../utils/date';
import type { StatementSectionSummary } from '../../reconcile/types';

function Fact({ label, value, tone }: { label: string; value: string; tone?: 'danger' }) {
  return (
    <View style={styles.fact}>
      <Caption>{label}</Caption>
      <AppText weight="semibold" tabular tone={tone}>
        {value}
      </AppText>
    </View>
  );
}

/** A card's latest statement: what is due and when, and the way to the rest. */
export function StatementPanel({
  latest,
  count,
  balance,
  onView,
  onOpenAll
}: {
  latest: StatementSectionSummary | null;
  count: number;
  balance: number;
  onView: () => void;
  onOpenAll: () => void;
}) {
  return (
    <View style={styles.panel}>
      <View style={layout.rowSm}>
        <FileText size={16} color={colors.primary} />
        <AppText weight="semibold" style={layout.grow}>
          {latest ? 'Latest statement' : 'Statements'}
        </AppText>
        {latest?.periodStart && latest.periodEnd ? (
          <Caption>{`${formatDayMonthYear(latest.periodStart)} – ${formatDayMonthYear(latest.periodEnd)}`}</Caption>
        ) : null}
      </View>
      {latest ? (
        <View style={layout.columns}>
          <Fact label="Total due" value={latest.totalDue != null ? formatCurrency(latest.totalDue) : '—'} />
          <Fact label="Due on" value={latest.dueDate ? formatDayMonthYear(latest.dueDate.slice(0, 10)) : '—'} />
          <Fact label="Owed now" value={formatCurrency(Math.max(-balance, 0))} tone={balance < 0 ? 'danger' : undefined} />
        </View>
      ) : (
        <Caption>
          Upload this card's statement PDF to check it against your transactions and see the amount due.
        </Caption>
      )}
      <View style={layout.columns}>
        {latest ? (
          <Button size="sm" style={layout.grow} onPress={onView}>
            View statement
          </Button>
        ) : null}
        <Button
          variant="secondary"
          size="sm"
          style={layout.grow}
          onPress={onOpenAll}
        >
          {count ? `All statements · ${count}` : 'Upload a statement'}
        </Button>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  panel: {
    gap: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.surface,
    padding: spacing.md
  },
  fact: {
    flex: 1,
    minWidth: 0,
    gap: 2,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm
  }
});
