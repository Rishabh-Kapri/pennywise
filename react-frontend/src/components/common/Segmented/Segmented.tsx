import type { ReactNode } from 'react';
import styles from './Segmented.module.css';

export interface SegmentedProps<T extends string> {
  label: string;
  options: ReadonlyArray<{ value: T; label: ReactNode; title?: string; disabled?: boolean }>;
  value: T;
  onChange: (value: T) => void;
  size?: 'sm' | 'md';
  /** Stretch the segments across the container. */
  block?: boolean;
  className?: string;
}

/** A row of mutually exclusive options: a view switch, a match type, inflow/outflow. */
export function Segmented<T extends string>({
  label,
  options,
  value,
  onChange,
  size = 'sm',
  block = false,
  className,
}: SegmentedProps<T>) {
  const classes = [styles.segmented, styles[size], block && styles.block, className].filter(Boolean).join(' ');
  return (
    <div className={classes} role="radiogroup" aria-label={label}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          className={styles.segment}
          aria-checked={option.value === value}
          title={option.title}
          disabled={option.disabled}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
