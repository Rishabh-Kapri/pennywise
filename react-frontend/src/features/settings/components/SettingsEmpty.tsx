import type { ComponentType, ReactNode } from 'react';
import type { IconProps } from '@phosphor-icons/react';
import styles from './SettingsEmpty.module.css';

interface Props {
  icon: ComponentType<IconProps>;
  title: string;
  children?: ReactNode;
  action?: ReactNode;
  success?: boolean;
}

export function SettingsEmpty({ icon: Icon, title, children, action, success }: Props) {
  return (
    <div className={styles.empty}>
      <Icon size={32} weight="duotone" aria-hidden="true" className={success ? styles.success : styles.icon} />
      <h3>{title}</h3>
      {children && <p>{children}</p>}
      {action}
    </div>
  );
}
