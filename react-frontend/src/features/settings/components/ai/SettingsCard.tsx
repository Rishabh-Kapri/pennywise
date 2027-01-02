import type { ReactNode } from 'react';
import card from '../Card.module.css';
import styles from './SettingsCard.module.css';

export function SettingsCard({
  icon,
  title,
  description,
  aside,
  children,
}: {
  icon: ReactNode;
  title: string;
  description?: string;
  aside?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className={`${card.card} ${styles.card}`}>
      <header className={styles.header}>
        <h3><span className={styles.icon} aria-hidden="true">{icon}</span>{title}</h3>
        {aside && <div className={styles.aside}>{aside}</div>}
        {description && <p>{description}</p>}
      </header>
      {children}
    </section>
  );
}
