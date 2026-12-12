import type { HTMLAttributes } from 'react';
import styles from './Pill.module.css';

export type PillTone = 'neutral' | 'accent' | 'success' | 'warning' | 'danger';

export interface PillProps extends HTMLAttributes<HTMLSpanElement> {
  tone?: PillTone;
  /** solid: filled with the tone's colour; outline: border only. */
  variant?: 'soft' | 'solid' | 'outline';
  size?: 'sm' | 'md';
  /** Small caps label, for states such as PAUSED or DUE. */
  caps?: boolean;
}

/** A status, count or label in a rounded capsule. Not clickable: use Button for that. */
export function Pill({ tone = 'neutral', variant = 'soft', size = 'md', caps = false, className, ...rest }: PillProps) {
  const classes = [styles.pill, styles[tone], styles[variant], styles[size], caps && styles.caps, className]
    .filter(Boolean)
    .join(' ');
  return <span className={classes} data-tone={tone} {...rest} />;
}
