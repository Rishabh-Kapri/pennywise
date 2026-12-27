import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AlertCircle, CheckCircle2 } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { money } from '../statementIdentity';
import type { StatementSectionReconciliation } from '../types';

export function BalanceCheck({ check }: { check: NonNullable<StatementSectionReconciliation['balanceCheck']> }) {
  return check.ok ? (
    <View style={[styles.banner, layout.tintSuccess]}>
      <CheckCircle2 size={16} color={colors.success} />
      <AppText variant="caption" style={layout.grow}>
        The rows add up to the statement's closing balance of {money(check.reported)}.
      </AppText>
    </View>
  ) : (
    <View style={[styles.banner, layout.tintWarning]}>
      <AlertCircle size={16} color={colors.warning} />
      <AppText variant="caption" style={layout.grow}>
        The rows add up to {money(check.computed)}, but the statement closes at{' '}
        {money(check.reported)} (off by {money(Math.abs(check.difference))}). A row may have
        been missed or misread.
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  banner: {
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'flex-start',
    padding: spacing.md,
    borderRadius: radii.md
  }
});
