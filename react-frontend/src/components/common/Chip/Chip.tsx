import type { ButtonHTMLAttributes, HTMLAttributes, ReactNode } from 'react';
import styles from './Chip.module.css';

export interface ChipProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** Selected: a filter that is on. */
  active?: boolean;
  /** A number after the label, such as how many rows the filter matches. */
  count?: ReactNode;
  /** warning / accent colour an inactive chip that needs attention. */
  tone?: 'neutral' | 'accent' | 'warning';
}

/** A toggleable filter chip. A read-only label is a Pill. */
export function Chip({
  active = false,
  count,
  tone = 'neutral',
  type = 'button',
  className,
  children,
  ...rest
}: ChipProps) {
  const classes = [styles.chip, styles[tone], className].filter(Boolean).join(' ');
  return (
    <button
      type={type}
      className={classes}
      data-active={active || undefined}
      aria-pressed={rest.role ? undefined : active}
      {...rest}
    >
      {children}
      {count !== undefined && <span className={styles.count}>{count}</span>}
    </button>
  );
}

/** Lays chips out in a wrapping row. */
export function ChipGroup({ className, ...rest }: HTMLAttributes<HTMLDivElement>) {
  return <div role="group" className={[styles.group, className].filter(Boolean).join(' ')} {...rest} />;
}
