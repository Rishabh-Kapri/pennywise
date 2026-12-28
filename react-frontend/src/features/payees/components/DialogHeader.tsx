import type { ReactNode } from 'react';
import { X } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import styles from './PayeeDialog.module.css';

interface Props {
  icon: ReactNode;
  danger?: boolean;
  title: string;
  children: ReactNode;
  /** Adds a close button. */
  onClose?: () => void;
}

export function DialogHeader({ icon, danger, title, children, onClose }: Props) {
  return (
    <header className={styles.header}>
      <span className={`${styles.icon} ${danger ? styles.iconDanger : ''}`}>{icon}</span>
      <div>
        <h2>{title}</h2>
        {children}
      </div>
      {onClose && <IconButton label="Close" size="sm" icon={<X size={16} />} onClick={onClose} />}
    </header>
  );
}
