import { Pressable, StyleSheet, View } from 'react-native';
import { Trash2 } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors } from '../../../theme';
import type { TransactionForm } from '../hooks/useTransactionDraft';

export function EditorFooter({
  form,
  showProblems,
  onReject
}: {
  form: TransactionForm;
  /** what still keeps it from being saved, in words */
  showProblems: boolean;
  onReject: () => void;
}) {
  const { draft, missing, splitError, saving, error, save, confirmDelete } = form;
  const needsReview = draft.id && draft.status === 'UNAPPROVED';
  return (
    <View style={layout.gapSm}>
      {error ? (
        <AppText variant="caption" tone="danger">
          {error}
        </AppText>
      ) : missing.length && showProblems ? (
        <Caption>Add {missing.join(', ')} to save</Caption>
      ) : splitError && showProblems ? (
        <AppText variant="caption" tone="danger">
          {splitError}
        </AppText>
      ) : null}
      <View style={layout.rowSm}>
        {draft.id ? (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Delete transaction"
            style={({ pressed }) => [styles.deleteButton, pressed && layout.pressed]}
            onPress={confirmDelete}
          >
            <Trash2 size={18} color={colors.danger} />
          </Pressable>
        ) : null}
        {needsReview ? (
          <Button variant="secondary" style={layout.fill} onPress={onReject}>
            Reject
          </Button>
        ) : null}
        <Button
          style={layout.fill}
          disabled={Boolean(missing.length || splitError) || saving}
          onPress={() => void save()}
        >
          {saving ? 'Saving…' : needsReview ? 'Approve & save' : 'Save'}
        </Button>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  deleteButton: {
    width: 50,
    height: 50,
    borderRadius: 25,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.dangerMuted
  }
});
