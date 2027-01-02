import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { DocumentSharing } from '../../sharing/DocumentSharing';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { EmailBackfill } from '@/features/mail/EmailBackfill';
import { GoogleSignIn } from '@/features/auth/components/GoogleSignIn';
import { useMailConnections, type MailConnection } from '@/features/mail/useMailConnections';
import { useSyncStatus } from '@/features/mail/useSyncStatus';
import { ArrowClockwise, ClockCounterClockwise, LinkBreak, Pause, Play, CheckCircle, CircleNotch, EnvelopeSimple, PauseCircle, Warning } from '@phosphor-icons/react';
import { useState } from 'react';
import { Button, Pill } from '@/components/common';
import styles from './MailSettings.module.css';

const when = (at: string) =>
  new Date(at).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });

function MailStatus({ connection }: { connection: MailConnection }) {
  if (connection.status === 'needs_reconnect') {
    return <Pill tone="warning"><Warning size={15} weight="fill" />Access ended</Pill>;
  }
  if (connection.pausedAt) return <Pill><PauseCircle size={15} weight="fill" />Paused</Pill>;
  if (connection.status === 'error') return <Pill tone="warning"><Warning size={15} weight="fill" />Check failed</Pill>;
  return <Pill tone="success"><CheckCircle size={15} weight="fill" />Active</Pill>;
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
        <div className={styles.identity}>
          <EnvelopeSimple size={21} weight="duotone" aria-hidden="true" />
          <strong className={styles.account}>{connection.account}</strong>
          <MailStatus connection={connection} />
        </div>
        <div className={styles.times}>
          <span>{connection.lastSyncAt ? `Last checked ${when(connection.lastSyncAt)}` : 'Not checked yet'}</span>
          {lastImportAt && <span>Last import {when(lastImportAt)}</span>}
        </div>
        {connection.status === 'needs_reconnect' ? (
          <p>Reconnect to resume.</p>
        ) : paused && <p>Mail that arrives now won't be imported.</p>}
        {!readOnly && <DocumentSharing connectionId={connection.id} />}
        {confirming && <p role="status">Disconnect from this budget? Imported transactions stay.</p>}
        {!readOnly && (
          <div className={styles.actions}>
            {confirming ? (
              <>
                <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(false)}>
                  Keep
                </Button>
                <Button variant="dangerGhost" size="sm" disabled={busy} onClick={() => void run(onDisconnect)}>
                  <LinkBreak size={16} />Disconnect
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
                  <Button variant="soft" size="sm" disabled={busy} onClick={() => void run(onSyncNow)}>
                    <ArrowClockwise size={16} />
                    {connection.status === 'error' ? 'Try again' : 'Sync now'}
                  </Button>
                )}
                {canPause && (
                  <Button variant="ghost" size="sm" aria-expanded={importing} onClick={() => setImporting(!importing)}>
                    <ClockCounterClockwise size={16} />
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
                    {paused ? <Play size={16} /> : <Pause size={16} />}
                    {paused ? 'Resume' : 'Pause'}
                  </Button>
                )}
                <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(true)}>
                  <LinkBreak size={16} />Disconnect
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
  const connectButton = !isDemoUser && (
    <Button variant="primary" disabled={connecting} onClick={() => connect()}>
      {connecting ? <CircleNotch size={18} className={styles.spin} /> : <EnvelopeSimple size={18} />}
      {connections?.length ? 'Connect another Gmail' : 'Connect Gmail'}
    </Button>
  );

  return (
    <div className={styles.page}>
      {loadError && <p className={styles.notice}>{loadError}</p>}
      {!connections && !loadError && <p className={styles.muted}>Loading…</p>}

      {connections?.length === 0 && (
        <SettingsEmpty icon={EnvelopeSimple} title="Turn bank emails into transactions" action={connectButton}>
          Only your Gmail connections appear here. Connect your own inbox to import bank alerts into this budget.
          Members can see imported transactions. Original emails and statements stay private unless you share them.
        </SettingsEmpty>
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

      {connections && connections.length > 0 && <div>{connectButton}</div>}
      {isDemoUser && <p className={styles.muted}>Email sync isn't available in the demo.</p>}
    </div>
  );
}
