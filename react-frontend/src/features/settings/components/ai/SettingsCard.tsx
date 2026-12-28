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
        <span className={styles.icon}>{icon}</span>
        <div className={styles.title}>
          <h3>{title}</h3>
          {description && <p>{description}</p>}
        </div>
        {aside && <div className={styles.aside}>{aside}</div>}
      </header>
      {children}
    </section>
  );
}
