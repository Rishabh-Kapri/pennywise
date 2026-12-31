import type { ReactNode } from 'react';
import { Pressable, StyleSheet } from 'react-native';
import { Check, ChevronRight, TriangleAlert, type LucideIcon } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';

/** One line of the review form: what it is on the left, its value on the right. */
export function FormRow({
  label,
  icon: Icon,
  value,
  placeholder = 'Choose',
  unsure = false,
  divider = true,
  onPress
}: {
  label: string;
  icon?: LucideIcon;
  value?: string;
  placeholder?: string;
  /** the pipeline wasn't sure it read this right */
  unsure?: boolean;
  divider?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${label}: ${value || placeholder}${unsure ? ', check this' : ''}`}
      style={({ pressed }) => [styles.formRow, divider && styles.divider, pressed && styles.pressed]}
      onPress={onPress}
    >
      {Icon ? <Icon size={16} color={value ? colors.textTertiary : colors.warning} /> : null}
      <AppText muted>{label}</AppText>
      {unsure ? <TriangleAlert size={12} color={colors.warning} /> : null}
      {unsure ? (
        <AppText variant="caption" style={layout.textWarning}>
          check this
        </AppText>
      ) : null}
      <AppText numberOfLines={1} weight={value ? 'medium' : 'semibold'} style={[styles.value, !value && layout.textWarning]}>
        {value || placeholder}
      </AppText>
      <ChevronRight size={16} color={colors.faint} />
    </Pressable>
  );
}

/** One of several choices, ticked when it's the current one. */
export function ChoiceRow({
  label,
  selected,
  divider,
  onPress
}: {
  label: string;
  selected: boolean;
  divider: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="radio"
      accessibilityState={{ selected }}
      style={({ pressed }) => [styles.choice, divider && styles.divider, pressed && styles.pressed]}
      onPress={onPress}
    >
      <AppText
        numberOfLines={1}
        tone={selected ? 'primary' : undefined}
        weight={selected ? 'semibold' : undefined}
        style={layout.grow}
      >
        {label}
      </AppText>
      {selected ? <Check size={18} color={colors.primary} /> : null}
    </Pressable>
  );
}

/** A quiet action under the main buttons. */
export function TextAction({
  children,
  tone = 'primary',
  disabled,
  onPress
}: {
  children: ReactNode;
  tone?: 'primary' | 'danger';
  disabled?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      disabled={disabled}
      style={({ pressed }) => [styles.textAction, pressed && styles.pressed, disabled && layout.disabled]}
      onPress={onPress}
    >
      <AppText variant="caption" weight="semibold" tone={tone} numberOfLines={1}>
        {children}
      </AppText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  pressed: { opacity: 0.6 },
  formRow: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, minHeight: 48 },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderLight },
  value: { flex: 1, minWidth: 0, textAlign: 'right' },
  choice: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, minHeight: 46 },
  textAction: { flex: 1, minHeight: 40, alignItems: 'center', justifyContent: 'center', paddingHorizontal: spacing.xs }
});
