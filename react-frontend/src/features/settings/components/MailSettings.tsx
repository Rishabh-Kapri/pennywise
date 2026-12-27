import { DocumentSharing } from '../../sharing/DocumentSharing';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { EmailBackfill } from '@/features/mail/EmailBackfill';
import { GoogleSignIn } from '@/features/auth/components/GoogleSignIn';
import { useMailConnections, type MailConnection } from '@/features/mail/useMailConnections';
import { useSyncStatus } from '@/features/mail/useSyncStatus';
import { CheckCircle, CircleNotch, EnvelopeSimple, PauseCircle, Warning } from '@phosphor-icons/react';
import { useState } from 'react';
import { Button } from '@/components/common';
import styles from './MailSettings.module.css';

const when = (at: string) =>
  new Date(at).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

/** The last check and the last import are different: a quiet mailbox is still fine. */
function statusText(connection: MailConnection, lastImportAt?: string | null): string {
  const imported = lastImportAt ? ` · last import ${when(lastImportAt)}` : '';
  const checked = connection.lastSyncAt ? `Last checked ${when(connection.lastSyncAt)}` : 'Not checked yet';
  if (connection.status === 'needs_reconnect') return `Access ended. Reconnect to resume. ${checked}${imported}`;
  if (connection.pausedAt) return `Paused. Mail that arrives now won't be imported. ${checked}${imported}`;
  if (connection.status === 'error') return `The last check didn't work. ${checked}${imported}`;
  return checked + imported;
}

function StatusIcon({ connection }: { connection: MailConnection }) {
  if (connection.status !== 'active') return <Warning size={20} weight="fill" className={styles.warn} />;
  if (connection.pausedAt) return <PauseCircle size={20} weight="fill" className={styles.paused} />;
  return <CheckCircle size={20} weight="fill" className={styles.ok} />;
}

interface MailRowProps {
  connection: MailConnection;
  lastImportAt?: string | null;
  connecting: boolean;
  readOnly: boolean;
  onReconnect: () => void;
  onSyncNow: () => Promise<unknown>;
  onSetPaused: (paused: boolean) => Promise<unknown>;
  onDisconnect: () => Promise<unknown>;
}

function MailRow({ connection, lastImportAt, connecting, readOnly, onReconnect, onSyncNow, onSetPaused, onDisconnect }: MailRowProps) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [importing, setImporting] = useState(false);

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await action();
    } finally {
      setBusy(false);
    }
  };

  const paused = Boolean(connection.pausedAt);
  const canReconnect = connection.status !== 'active';
  const canPause = connection.status !== 'needs_reconnect';
  const canSync = canPause && !paused;

  return (
    <>
      <li className={styles.row}>
        <StatusIcon connection={connection} />
        <span className={styles.rowText}>
          <span className={styles.account}>{connection.account}</span>
          <span className={styles.muted}>
            {confirming ? 'Disconnect from this budget? Imported transactions stay.' : statusText(connection, lastImportAt)}
          </span>
          {!readOnly && <DocumentSharing connectionId={connection.id} />}
        </span>
        {!readOnly && (
          <div className={styles.actions}>
            {confirming ? (
              <>
                <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(false)}>
                  Keep
                </Button>
                <Button variant="dangerGhost" size="sm" disabled={busy} onClick={() => void run(onDisconnect)}>
                  Disconnect
                </Button>
              </>
            ) : (
              <>
                {canReconnect && (
                  <Button variant="soft" size="sm" disabled={connecting} onClick={onReconnect}>
                    Reconnect
                  </Button>
                )}
                {canSync && (
                  <Button variant="ghost" size="sm" disabled={busy} onClick={() => void run(onSyncNow)}>
                    {connection.status === 'error' ? 'Try again' : 'Sync now'}
                  </Button>
                )}
                {canPause && (
                  <Button variant="ghost" size="sm" onClick={() => setImporting(!importing)}>
                    {importing ? 'Close import' : 'Import past emails'}
                  </Button>
                )}
                {canPause && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={busy}
                    onClick={() => void run(() => onSetPaused(!paused))}
                  >
                    {paused ? 'Resume' : 'Pause'}
                  </Button>
                )}
                <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(true)}>
                  Disconnect
                </Button>
              </>
            )}
          </div>
        )}
      </li>
      {importing && canPause && !readOnly && (
        <li className={styles.backfill}>
          <EmailBackfill connectionId={connection.id} />
        </li>
      )}
    </>
  );
}

export function MailSettings() {
  return (
    <GoogleSignIn>
      <MailSettingsContent />
    </GoogleSignIn>
  );
}

function MailSettingsContent() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const { connections, loadError, connecting, connect, setPaused, syncNow, disconnect } = useMailConnections();
  const sync = useSyncStatus();

  return (
    <div className={styles.page}>
      {loadError && <p className={styles.notice}>{loadError}</p>}
      {!connections && !loadError && <p className={styles.muted}>Loading…</p>}

      {connections?.length === 0 && (
        <div className={styles.empty}>
          <EnvelopeSimple size={28} />
          <h3>Turn bank emails into transactions</h3>
          <p>Only your Gmail connections appear here. Connect your own inbox to import bank alerts into this budget. Members can see imported transactions. Original emails and statements stay private unless you share them.</p>
        </div>
      )}

      {connections && connections.length > 0 && (
        <ul className={styles.list}>
          {connections.map((connection) => (
            <MailRow
              key={connection.id}
              connection={connection}
              lastImportAt={sync?.mailboxes.find((m) => m.id === connection.id)?.lastImportAt}
              connecting={connecting}
              readOnly={isDemoUser}
              onReconnect={() => connect(connection.account)}
              onSyncNow={() => syncNow(connection)}
              onSetPaused={(paused) => setPaused(connection, paused)}
              onDisconnect={() => disconnect(connection)}
            />
          ))}
        </ul>
      )}

      {connections && !isDemoUser && (
        <div>
          <Button variant="primary" disabled={connecting} onClick={() => connect()}>
            {connecting ? <CircleNotch size={18} className={styles.spin} /> : <EnvelopeSimple size={18} />}
            {connections.length > 0 ? 'Connect another Gmail' : 'Connect Gmail'}
          </Button>
        </div>
      )}
      {isDemoUser && <p className={styles.muted}>Email sync isn't available in the demo.</p>}
    </div>
  );
}
