import { useEffect, useState } from 'react';
import { Button } from '@/components/common';
import { apiClient } from '../../utils/api';
import { shortDay } from '@/utils/date.utils';
import styles from '../owed/Owed.module.css';
import type { Bill, BillMessage } from './useBills';

/** The email or text a bill was read from, and its PDFs, to copy the details from. */
export function BillSource({ bill }: { bill: Bill }) {
  const [message, setMessage] = useState<BillMessage>();
  const [error, setError] = useState('');
  const [opening, setOpening] = useState(false);
  useEffect(() => {
    let live = true;
    apiClient.get<BillMessage>(`bills/${bill.id}/message`).then(
      (m) => live && setMessage(m),
      (e) => live && setError(e instanceof Error && e.message ? e.message : 'Could not open the message.'),
    );
    return () => {
      live = false;
    };
  }, [bill.id]);
  const open = (n: number) => {
    setOpening(true);
    setError('');
    apiClient
      .openFile(`bills/${bill.id}/message/files/${n}`)
      .catch(() => setError('Could not download the bill from your email. Check that the mailbox is still connected.'))
      .finally(() => setOpening(false));
  };
  return (
    <div className={styles.suggestion} aria-busy={!message && !error}>
      {message && (
        <>
          <span className={styles.name}>{message.subject || message.sender}</span>
          <span className={styles.muted}>
            {message.subject && `${message.sender} · `}
            {shortDay(new Date(message.receivedAt).toLocaleDateString('en-CA'))}
          </span>
          {message.files.length > 0 && (
            <div className={styles.actions}>
              {message.files.map((name, n) => (
                <Button key={n} size="sm" variant="secondary" disabled={opening} title={name} onClick={() => open(n)}>
                  {message.files.length > 1 ? `Open ${name}` : 'Open the bill'}
                </Button>
              ))}
            </div>
          )}
          {message.text.trim() && (
            <div className={styles.message} tabIndex={0} role="group" aria-label="Message">
              {message.text.trim()}
            </div>
          )}
        </>
      )}
      {!message && !error && <span className={styles.muted}>Loading the message…</span>}
      {error && <span role="alert">{error}</span>}
    </div>
  );
}
