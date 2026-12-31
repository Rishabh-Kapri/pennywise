import { Warning } from '@phosphor-icons/react';
import type { ReactNode } from 'react';
import { markText, messageFields, reachedBy, type MessageRead } from '../messageRead';
import styles from './MessageFacts.module.css';

/**
 * A bank message beside what was read from it. `at` is the step being looked
 * at: what later steps found isn't known yet. `last` is the last step that ran
 * once the run is over, so what's missing after it is missing for good.
 */
export function MessageFacts({
  title,
  when,
  text,
  read,
  unsure,
  at,
  last,
  children,
}: {
  title?: string;
  when?: string;
  text?: string;
  read: MessageRead;
  unsure?: string[];
  at: string;
  last?: string;
  /** Under the details: what it came to. */
  children?: ReactNode;
}) {
  const fields = messageFields(read, unsure);
  return (
    <div className={styles.split}>
      {text && (
        <div className={styles.message}>
          {(title || when) && (
            <p className={styles.from}>
              <span>{title}</span>
              <span className={styles.when}>{when}</span>
            </p>
          )}
          <div className={styles.text} tabIndex={0} role="group" aria-label="Message">
            {markText(text, read).map((piece, i) =>
              piece.from ? (
                <mark key={i} data-on={reachedBy(at, piece.from) || undefined}>
                  {piece.text}
                </mark>
              ) : (
                piece.text
              ),
            )}
          </div>
        </div>
      )}
      <div className={styles.side}>
        <dl className={styles.fields}>
          {fields.map(({ label, value, from, unsure: doubted }) => {
            const known = reachedBy(at, from);
            const missing = known ? 'Not found' : last && !reachedBy(last, from) ? 'Not read' : 'Not known yet';
            return (
              <div key={label} data-on={(known && Boolean(value)) || undefined}>
                <dt>{label}</dt>
                <dd>
                  {known && doubted && (
                    <span className={styles.unsure}>
                      <Warning size={13} weight="fill" aria-hidden />
                      unsure
                    </span>
                  )}
                  {known && value ? value : missing}
                </dd>
              </div>
            );
          })}
        </dl>
        {children}
      </div>
    </div>
  );
}
