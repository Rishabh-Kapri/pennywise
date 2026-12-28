import { CheckCircle } from '@phosphor-icons/react';
import styles from './EmptyTab.module.css';

export function EmptyTab({ ok, title, children }: { ok?: boolean; title: string; children: string }) {
  return (
    <div className={styles.emptyTab}>
      {ok && <CheckCircle size={32} weight="fill" />}
      <strong>{title}</strong>
      <span>{children}</span>
    </div>
  );
}
