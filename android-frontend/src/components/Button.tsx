import type { PropsWithChildren } from 'react';
import { Pressable, StyleSheet, type PressableProps } from 'react-native';
import type { LucideIcon } from 'lucide-react-native';
import { colors, radii, spacing } from '../theme';
import { layout } from './layout';
import { AppText } from './AppText';
import { Spinner } from './Motion';

type Props = PropsWithChildren<
  PressableProps & {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
    size?: 'md' | 'sm';
    icon?: LucideIcon;
    /** Turns the icon into a spinner and stops presses. */
    busy?: boolean;
  }
>;

export function Button({ children, variant = 'primary', size = 'md', icon: Icon, busy = false, style, ...props }: Props) {
  const disabled = props.disabled || busy;
  const tint = { primary: colors.onPrimary, secondary: colors.text, ghost: colors.primary, danger: colors.danger }[variant];
  const glyph = size === 'sm' ? 15 : 18;
  return (
    <Pressable
      {...props}
      disabled={disabled}
      accessibilityState={{ ...props.accessibilityState, busy, disabled: Boolean(disabled) }}
      style={({ pressed }) => [
        styles.base,
        size === 'sm' && styles.small,
        variant === 'primary' && styles.primary,
        variant === 'secondary' && layout.tintStrong,
        variant === 'ghost' && styles.ghost,
        variant === 'danger' && layout.tintDanger,
        pressed && styles.pressed,
        disabled && layout.disabled,
        typeof style === 'function' ? style({ pressed }) : style
      ]}
    >
      {busy ? <Spinner size={glyph} color={tint} /> : Icon ? <Icon size={glyph} color={tint} /> : null}
      {typeof children === 'string' || typeof children === 'number' ? (
        <AppText
          weight="semibold"
          style={[
            layout.textCenter,
            layout.shrink,
            variant === 'primary' && styles.primaryLabel,
            variant === 'danger' && layout.textDanger,
            variant === 'ghost' && layout.textPrimary
          ]}
        >
          {children}
        </AppText>
      ) : (
        children
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    flexDirection: 'row',
    gap: spacing.sm,
    minHeight: 50,
    borderRadius: radii.full,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xl
  },
  small: {
    minHeight: 38,
    paddingHorizontal: spacing.lg
  },
  primary: {
    backgroundColor: colors.primary
  },
  ghost: {
    backgroundColor: 'transparent'
  },
  primaryLabel: {
    color: colors.onPrimary
  },
  pressed: {
    opacity: 0.72
  }
});
