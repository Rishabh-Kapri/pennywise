import type { ReactNode } from 'react';
import styles from './Scene.module.css';

/** The app up close, tilted and out of focus at the edges, behind a page's headline. Plays once and stays. */
export function Scene({ children }: { children: ReactNode }) {
  return (
    <div className={styles.scene} aria-hidden="true">
      <div className={styles.plane}>{children}</div>
    </div>
  );
}

/** Text as someone types it, holding its full width from the start. */
export function Typed({ text, count, by }: { text: string; count: number; by: 'Cipher' | 'Penny' }) {
  const typed = Math.max(0, count);
  return (
    <span className={styles.typed} data-by={by}>
      <span>{text.slice(0, typed)}</span>
      {typed > 0 && (
        <i>
          <b>{by}</b>
        </i>
      )}
      <span className={styles.rest}>{text.slice(typed)}</span>
    </span>
  );
}
