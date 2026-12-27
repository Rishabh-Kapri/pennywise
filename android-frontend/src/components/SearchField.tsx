import { Pressable, StyleSheet, TextInput, View, type StyleProp, type TextInputProps, type ViewStyle } from 'react-native';
import { Search, X } from 'lucide-react-native';
import { colors, radii, spacing } from '../theme';

type SearchFieldProps = Omit<TextInputProps, 'style'> & {
  value: string;
  onChangeText: (value: string) => void;
  iconSize?: number;
  style?: StyleProp<ViewStyle>;
  inputStyle?: TextInputProps['style'];
};

/** A rounded search box with a button that empties it. */
export function SearchField({ value, onChangeText, iconSize = 17, style, inputStyle, ...input }: SearchFieldProps) {
  return (
    <View style={[styles.box, style]}>
      <Search size={iconSize} color={colors.faint} />
      <TextInput
        value={value}
        onChangeText={onChangeText}
        placeholderTextColor={colors.faint}
        style={[styles.input, inputStyle]}
        {...input}
      />
      {value ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Clear search" hitSlop={8} onPress={() => onChangeText('')}>
          <X size={16} color={colors.faint} />
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 44,
    borderRadius: radii.full,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.surface
  },
  input: {
    flex: 1,
    color: colors.text,
    fontSize: 15
  }
});
