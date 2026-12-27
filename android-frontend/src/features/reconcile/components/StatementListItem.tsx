import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { AlertCircle, FileText, RotateCw } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { ProgressBar } from '../../../components/ProgressBar';
import { colors, radii, spacing } from '../../../theme';
import { StatementIdentityView } from './StatementIdentityView';
import { percentOf, statementProgressLabel } from '../statementApi';
import { longDay, statementIdentity } from '../statementIdentity';
import type { Account } from '../../accounts/types';
import type { StatementImport } from '../types';

interface StatementListItemProps {
  statement: StatementImport;
  accounts: Account[];
  onOpen: () => void;
  onRemove: () => void;
  onRetry: () => void;
}

/** One upload: whose statement it is once read, or how far reading got. */
export function StatementListItem({ statement: imp, accounts, onOpen, onRemove, onRetry }: StatementListItemProps) {
  const percent = percentOf(imp);

  return (
    <Pressable
      style={({ pressed }) => pressed && styles.pressed}
      onPress={onOpen}
      onLongPress={onRemove}
    >
      <Card style={styles.itemCard}>
        {imp.status === 'ready' && imp.summary?.length ? (
          <StatementIdentityView identity={statementIdentity(imp.summary[0], accounts)} more={imp.summary.length - 1}>
            {imp.rowCount} rows · {imp.fileName}
          </StatementIdentityView>
        ) : (
          <View style={layout.rowMd}>
            <View style={[styles.fileIcon, imp.status === 'failed' && layout.tintDanger]}>
              {imp.status === 'failed' ? (
                <AlertCircle size={18} color={colors.danger} />
              ) : (
                <FileText size={18} color={colors.primary} />
              )}
            </View>
            <View style={layout.growTight}>
              <AppText weight="semibold" numberOfLines={1}>
                {imp.fileName}
              </AppText>
              {imp.status === 'processing' ? (
                <>
                  <Caption>{statementProgressLabel(imp)}</Caption>
                  <View style={styles.progress}>
                    {percent === null ? (
                      <ActivityIndicator size="small" color={colors.primary} />
                    ) : (
                      <ProgressBar percent={Math.max(percent, 4)} />
                    )}
                  </View>
                </>
              ) : imp.status === 'failed' ? (
                <AppText variant="caption" tone="danger">
                  Couldn't be read
                </AppText>
              ) : (
                <Caption>
                  {imp.rowCount} rows · uploaded {longDay(imp.createdAt)}
                </Caption>
              )}
            </View>
            {imp.status === 'failed' && imp.jobId ? (
              <Pressable
                accessibilityLabel={`Retry reading ${imp.fileName}`}
                hitSlop={8}
                onPress={onRetry}
              >
                <RotateCw size={18} color={colors.muted} />
              </Pressable>
            ) : null}
          </View>
        )}
      </Card>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  pressed: { opacity: 0.75 },
  itemCard: { padding: spacing.lg },
  fileIcon: {
    width: 40,
    height: 40,
    borderRadius: radii.sm,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted
  },
  progress: { marginTop: spacing.xs }
});
