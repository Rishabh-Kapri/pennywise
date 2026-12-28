import { StyleSheet, TextInput, View, type StyleProp, type ViewStyle } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';

/** Asks for a locked statement's password. It's only used to render the PDF and is never stored. */
export function PdfPasswordPrompt({
  value,
  onChange,
  onSubmit,
  error,
  style
}: {
  value: string;
  onChange: (value: string) => void;
  onSubmit: (password: string) => void;
  error: string | null;
  style: StyleProp<ViewStyle>;
}) {
  return (
    <View style={style}>
      <Caption style={layout.textCenter}>This statement is locked. Enter its password to view it.</Caption>
      <TextInput
        value={value}
        onChangeText={onChange}
        onSubmitEditing={() => value && onSubmit(value)}
        secureTextEntry
        autoFocus
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="go"
        placeholder="PDF password"
        placeholderTextColor={colors.faint}
        style={styles.input}
      />
      {error ? (
        <AppText variant="caption" tone="danger">
          {error}
        </AppText>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  input: {
    alignSelf: 'stretch',
    minHeight: 44,
    paddingHorizontal: spacing.md,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    fontSize: 15
  }
});
