import { useCanEdit } from '../../sharing/useCanEdit';
import { Pressable, StyleSheet, View } from 'react-native';
import { Pencil } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';

/** A block of the category's own text; pressing it opens the sheet that edits it. */
export function EditableText({
  label,
  value,
  placeholder,
  onPress
}: {
  label: string;
  value?: string | null;
  placeholder: string;
  onPress: () => void;
}) {
  const canEdit = useCanEdit();
  const text = value?.trim();

  return (
    <Pressable
      disabled={!canEdit}
      accessibilityRole="button"
      accessibilityLabel={`Edit ${label.toLowerCase()}`}
      onPress={onPress}
      style={({ pressed }) => [styles.about, pressed && layout.pressed]}
    >
      <View style={layout.rowSm}>
        <AppText variant="label" tone="faint" style={layout.grow}>
          {label}
        </AppText>
        {canEdit && <Pencil size={14} color={colors.faint} />}
      </View>
      {text ? (
        <AppText>{text}</AppText>
      ) : (
        <AppText variant="caption" tone="faint">
          {placeholder}
        </AppText>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  about: {
    gap: spacing.xs,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surface
  }
});
