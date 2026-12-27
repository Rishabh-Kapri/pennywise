import type { PropsWithChildren } from 'react';
import { Pressable, StyleSheet, type PressableProps } from 'react-native';
import { colors, radii, spacing } from '../theme';
import { layout } from './layout';
import { AppText } from './AppText';

type Props = PropsWithChildren<
  PressableProps & {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
    size?: 'md' | 'sm';
  }
>;

export function Button({ children, variant = 'primary', size = 'md', style, ...props }: Props) {
  return (
    <Pressable
      {...props}
      style={({ pressed }) => [
        styles.base,
        size === 'sm' && styles.small,
        variant === 'primary' && styles.primary,
        variant === 'secondary' && layout.tintStrong,
        variant === 'ghost' && styles.ghost,
        variant === 'danger' && layout.tintDanger,
        pressed && styles.pressed,
        props.disabled && layout.disabled,
        typeof style === 'function' ? style({ pressed }) : style
      ]}
    >
      {typeof children === 'string' || typeof children === 'number' ? (
        <AppText
          weight="semibold"
          style={[
            layout.textCenter,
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
