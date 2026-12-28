import { StyleSheet, TextInput, View, type TextInputProps } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import { AI_PROVIDERS, type AIProviderName } from '../llmSetup';

/** Rows of keys and of models look the same. */
export const rowStyles = StyleSheet.create({
  list: { paddingVertical: spacing.xs },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, paddingVertical: spacing.md },
  off: { opacity: 0.55 },
  rowText: { flex: 1, minWidth: 0, gap: spacing.xs }
});

export type Tone = 'good' | 'bad' | 'neutral' | 'accent';

export function Pill({ label, tone }: { label: string; tone: Tone }) {
  return (
    <View
      style={[
        styles.pill,
        tone === 'good' && layout.tintSuccess,
        tone === 'bad' && layout.tintDanger,
        tone === 'accent' && layout.tintPrimary
      ]}
    >
      <AppText
        variant="caption"
        weight="medium"
        tone={tone === 'good' ? 'success' : tone === 'bad' ? 'danger' : tone === 'accent' ? 'primary' : 'muted'}
      >
        {label}
      </AppText>
    </View>
  );
}

export function Mark({ provider }: { provider: AIProviderName }) {
  return (
    <View style={styles.mark}>
      <AppText variant="caption" weight="semibold">{AI_PROVIDERS[provider].mark}</AppText>
    </View>
  );
}

export function Field({
  label,
  hint,
  ...input
}: { label: string; hint?: string } & TextInputProps) {
  return (
    <View style={layout.gapXs}>
      <AppText variant="label" tone="faint">{label}</AppText>
      <TextInput
        {...input}
        autoCapitalize="none"
        autoCorrect={false}
        placeholderTextColor={colors.faint}
        style={styles.input}
      />
      {hint ? <Caption>{hint}</Caption> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  mark: {
    width: 34,
    height: 34,
    borderRadius: radii.sm,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  pill: { paddingHorizontal: spacing.sm, paddingVertical: 2, borderRadius: radii.full, backgroundColor: colors.surfaceStrong },
  input: {
    minHeight: 46,
    paddingHorizontal: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    color: colors.text
  }
});
