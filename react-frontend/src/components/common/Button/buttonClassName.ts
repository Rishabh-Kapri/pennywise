import type { ButtonProps } from './Button';
import styles from './Button.module.css';

/** The Button classes, for a link (`<a>`, router `<Link>`) that should look like one. */
export function buttonClassName({
  variant = 'secondary',
  size = 'md',
  iconOnly = false,
  block = false,
  className,
}: Pick<ButtonProps, 'variant' | 'size' | 'iconOnly' | 'block' | 'className'> = {}) {
  return [styles.button, styles[variant], styles[size], iconOnly && styles.iconOnly, block && styles.block, className]
    .filter(Boolean)
    .join(' ');
}
