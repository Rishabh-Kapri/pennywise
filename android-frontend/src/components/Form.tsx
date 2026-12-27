import type { ReactNode } from 'react';
import { Pressable, StyleSheet, Switch, TextInput, View, type TextInputProps } from 'react-native';
import { layout } from './layout';
import { AppText, Caption } from './AppText';
import { colors, radii, spacing } from '../theme';

/** Labelled single-line text input. */
export function TextField({ label, ...props }: TextInputProps & { label?: string }) {
  return (
    <View style={layout.gapSm}>
      {label ? (
        <Caption>{label}</Caption>
      ) : null}
      <TextInput
        placeholderTextColor={colors.faint}
        accessibilityLabel={label}
        {...props}
        style={[layout.input, props.style]}
      />
    </View>
  );
}

/** Small rounded action for list rows: Join, Pause, Remove… */
export function PillButton({
  label,
  onPress,
  tone = 'default',
  disabled
}: {
  label: string;
  onPress: () => void;
  tone?: 'default' | 'primary' | 'danger';
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      disabled={disabled}
      hitSlop={4}
      onPress={onPress}
      style={({ pressed }) => [
        styles.pill,
        tone === 'primary' && styles.pillPrimary,
        tone === 'danger' && layout.tintDanger,
        pressed && layout.pressed,
        disabled && layout.disabled
      ]}
    >
      <AppText
        variant="caption"
        weight="semibold"
        tone={tone === 'primary' ? 'onPrimary' : tone === 'danger' ? 'danger' : undefined}
      >
        {label}
      </AppText>
    </Pressable>
  );
}

/** One choice out of a few, as a row of chips. */
export function ChoiceChips<T extends string>({
  options,
  value,
  onChange
}: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <View style={layout.wrap}>
      {options.map((option) => {
        const on = option.value === value;
        return (
          <Pressable
            key={option.value}
            accessibilityRole="radio"
            accessibilityState={{ selected: on }}
            onPress={() => onChange(option.value)}
            style={({ pressed }) => [styles.chip, on && layout.tintPrimary, pressed && layout.pressed]}
          >
            <AppText variant="caption" weight="semibold" tone={on ? 'primary' : undefined} muted={!on}>
              {option.label}
            </AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

/** A title, a line of detail and an on/off switch. */
export function SwitchRow({
  title,
  detail,
  value,
  onChange,
  disabled
}: {
  title: string;
  detail?: ReactNode;
  value: boolean;
  onChange: (value: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <View style={layout.rowMd}>
      <View style={styles.switchText}>
        <AppText weight="medium">{title}</AppText>
        {detail ? (
          <Caption>{detail}</Caption>
        ) : null}
      </View>
      <Switch
        value={value}
        onValueChange={onChange}
        disabled={disabled}
        trackColor={{ false: colors.surfaceTertiary, true: colors.primary }}
        thumbColor={colors.surface}
      />
    </View>
  );
}

/** A tinted card body for a load or save error. */
export function ErrorNote({ children }: { children: ReactNode }) {
  return (
    <View style={styles.error}>
      <AppText variant="caption" tone="danger">
        {children}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  pill: {
    minHeight: 32,
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  pillPrimary: {
    backgroundColor: colors.primary
  },
  chip: {
    minHeight: 34,
    paddingHorizontal: spacing.md,
    borderRadius: radii.full,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  switchText: {
    flex: 1,
    gap: 2
  },
  error: {
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.dangerMuted
  }
});
