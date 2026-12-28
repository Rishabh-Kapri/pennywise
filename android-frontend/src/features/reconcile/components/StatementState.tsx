import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { AlertCircle, RotateCw } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ProgressBar } from '../../../components/ProgressBar';
import { colors, spacing } from '../../../theme';
import { percentOf, statementProgressLabel } from '../statementApi';
import type { StatementImport } from '../types';

export function StatementReading({ statement: imp }: { statement: StatementImport }) {
  const percent = percentOf(imp);

  return (
    <Card style={styles.state}>
      <ActivityIndicator color={colors.primary} />
      <AppText variant="heading">Reading your statement{percent !== null ? ` · ${percent}%` : ''}</AppText>
      {percent !== null ? <ProgressBar percent={Math.max(percent, 4)} /> : null}
      <Caption style={layout.textCenter}>{statementProgressLabel(imp)}</Caption>
      <AppText variant="caption" tone="faint" style={layout.textCenter}>
        This can take a few minutes. You can leave this screen; reading carries on.
      </AppText>
    </Card>
  );
}

export function StatementFailed({ statement: imp, onRetry }: { statement: StatementImport; onRetry: () => void }) {
  return (
    <Card style={styles.state}>
      <AlertCircle size={28} color={colors.danger} />
      <AppText variant="heading">This statement couldn't be read</AppText>
      <Caption style={layout.textCenter}>
        {imp.originalPrivate ? 'The original is private.' : imp.error || 'If the PDF is locked with a password, delete it and upload it again with the password.'}
      </Caption>
      {!imp.originalPrivate && imp.jobId ? (
        <Button size="sm" onPress={onRetry}>
          <View style={layout.rowSm}>
            <RotateCw size={16} color={colors.onPrimary} />
            <AppText weight="semibold" tone="onPrimary">
              Try again
            </AppText>
          </View>
        </Button>
      ) : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  state: { alignItems: 'center', gap: spacing.md, padding: spacing.xl }
});
