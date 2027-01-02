import type { ComponentPropsWithRef } from 'react';
import styles from './Checkbox.module.css';

type Props = Omit<ComponentPropsWithRef<'input'>, 'type' | 'role'>;

export function Checkbox({ className = '', ...props }: Props) {
  return <input {...props} type="checkbox" className={`${styles.control} ${styles.box} ${className}`} />;
}

export function Switch({ className = '', ...props }: Props) {
  return <input {...props} type="checkbox" role="switch" className={`${styles.control} ${styles.track} ${className}`} />;
}
