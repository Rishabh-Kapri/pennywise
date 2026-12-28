import { useState } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { Sparkles } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ErrorNote, TextField } from '../../../components/Form';
import { Sheet } from '../../../components/Sheet';
import { colors, spacing } from '../../../theme';
import { suggestCategoryDescription, updateCategoryDetails } from '../store/categorySlice';
import { errorText } from '../../../utils/errors';

/**
 * Edits what belongs in a category (the web's Description field). The AI
 * button only drafts one into the box; Save stores it.
 */
export function DescriptionSheet({
  field,
  categoryId,
  categoryName,
  initial,
  onClose
}: {
  /** the note has no AI draft */
  field: 'description' | 'note';
  categoryId: string;
  categoryName: string;
  initial: string;
  onClose: () => void;
}) {
  const dispatch = useAppDispatch();
  const [text, setText] = useState(initial);
  const [suggesting, setSuggesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const suggest = async () => {
    setSuggesting(true);
    setError(null);
    try {
      setText(await suggestCategoryDescription(categoryId));
    } catch (err) {
      setError(errorText(err, "Couldn't get a suggestion right now"));
    } finally {
      setSuggesting(false);
    }
  };

  const save = async () => {
    if (text.trim() === initial.trim()) {
      onClose();
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await dispatch(updateCategoryDetails({ categoryId, [field]: text.trim() })).unwrap();
      onClose();
    } catch (err) {
      setError(errorText(err, `Couldn't save the ${field}`));
      setSaving(false);
    }
  };

  return (
    <Sheet
      visible
      title={field === 'note' ? 'Note' : 'Description'}
      subtitle={categoryName}
      onClose={onClose}
      footer={
        <View style={layout.columns}>
          {field === 'description' ? (
            <Button variant="secondary" style={layout.grow} disabled={suggesting || saving} onPress={() => void suggest()}>
              <View style={layout.rowSm}>
                {suggesting ? <ActivityIndicator size="small" color={colors.primary} /> : <Sparkles size={16} color={colors.primary} />}
                <AppText weight="semibold" tone="primary">
                  {suggesting ? 'Thinking…' : text.trim() ? 'Rewrite with AI' : 'Suggest with AI'}
                </AppText>
              </View>
            </Button>
          ) : null}
          <Button style={layout.grow} disabled={saving || suggesting} onPress={() => void save()}>
            {saving ? 'Saving…' : 'Save'}
          </Button>
        </View>
      }
    >
      <TextField
        value={text}
        onChangeText={setText}
        multiline
        maxLength={1000}
        placeholder={
          field === 'note'
            ? 'Anything to remember about this category'
            : 'e.g. Groceries and household supplies; not restaurants or delivery'
        }
        style={styles.descriptionInput}
        textAlignVertical="top"
      />
      {error ? <ErrorNote>{error}</ErrorNote> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  descriptionInput: {
    minHeight: 110,
    paddingTop: spacing.sm
  }
});
