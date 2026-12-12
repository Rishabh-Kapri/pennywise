import type { ButtonHTMLAttributes, Ref } from 'react';
import { buttonClassName } from './buttonClassName';

export type ButtonVariant = 'primary' | 'secondary' | 'soft' | 'ghost' | 'danger' | 'dangerGhost' | 'link';
export type ButtonSize = 'sm' | 'md' | 'lg';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** primary: the one main action. secondary: outlined. soft: accent tint.
   *  ghost: no chrome until hover. danger / dangerGhost: destructive.
   *  link: inline text, no box (size is ignored). */
  variant?: ButtonVariant;
  size?: ButtonSize;
  /** Square, for a lone icon; give it an aria-label. */
  iconOnly?: boolean;
  /** Full width of its container. */
  block?: boolean;
  ref?: Ref<HTMLButtonElement>;
}

/** The app's button. Icons go in children, before or after the label. */
export function Button({ variant, size, iconOnly, block, type = 'button', className, ...rest }: ButtonProps) {
  return (
    <button
      type={type}
      className={buttonClassName({ variant, size, iconOnly, block, className })}
      data-variant={variant ?? 'secondary'}
      {...rest}
    />
  );
}
