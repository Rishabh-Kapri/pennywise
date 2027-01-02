import type { IconProps } from '@phosphor-icons/react';
import type { ComponentType } from 'react';
import styles from './SettingsTitle.module.css';

export function SettingsTitle({ icon: Icon, children }: { icon: ComponentType<IconProps>; children: string }) {
  return (
    <h2 className={styles.title}>
      <Icon size={25} weight="duotone" aria-hidden="true" />
      {children}
    </h2>
  );
}
