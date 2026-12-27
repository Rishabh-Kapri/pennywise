import { Pressable, StyleSheet } from 'react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { rowStyles } from './rowParts';

/** What the screen's shared category picker is open for. */
export interface CategoryTarget {
  current: string;
  onSelect: (categoryId: string) => void;
}

/** Opens the screen's category picker; shows what was picked. */
export function CategoryButton({
  categoryId,
  categoryName,
  placeholder,
  onPress
}: {
  categoryId: string;
  categoryName: Record<string, string>;
  placeholder: string;
  onPress: () => void;
}) {
  return (
    <Pressable style={({ pressed }) => [styles.categoryButton, pressed && rowStyles.pressed]} onPress={onPress}>
      <AppText numberOfLines={1} tone={categoryId ? 'default' : 'faint'}>
        {categoryName[categoryId] ?? placeholder}
      </AppText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  categoryButton: {
    flex: 1,
    minWidth: 0,
    minHeight: 42,
    justifyContent: 'center',
    paddingHorizontal: spacing.md,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong
  }
});
