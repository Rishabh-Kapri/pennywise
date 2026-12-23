import { DocumentSharing } from '../../sharing/DocumentSharing';
import { useEffect, useState } from 'react';
import { Alert, Pressable, RefreshControl, ScrollView, StyleSheet, View } from 'react-native';
import { CircleAlert, CircleCheck, CirclePause, Mail, Square, SquareCheck } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { ErrorNote, PillButton, SwitchRow } from '../../../components/Form';
import { Screen } from '../../../components/Screen';
import { Sheet } from '../../../components/Sheet';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';
import { BACKFILL_DAYS, type BackfillCandidate, type MailConnection } from '../types';
import { useSyncStatus } from '../useSyncStatus';
import { useMailConnections } from '../useMailConnections';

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
  if (connection.status !== 'active') return <CircleAlert size={20} color={colors.warning} />;
  if (connection.pausedAt) return <CirclePause size={20} color={colors.muted} />;
  return <CircleCheck size={20} color={colors.success} />;
}

/** "Bank Alerts <alerts@bank.com>" → "Bank Alerts". */
function senderName(sender: string): string {
  return sender.replace(/\s*<[^>]*>\s*$/, '').replace(/^"|"$/g, '') || sender;
}

function plural(count: number): string {
  return `${count} email${count === 1 ? '' : 's'}`;
}

/** Imports recent emails: all of them, or only the ones ticked. Port of the web's EmailBackfill. */
function BackfillSheet({ connection, onClose }: { connection: MailConnection; onClose: () => void }) {
  const [candidates, setCandidates] = useState<BackfillCandidate[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [automatic, setAutomatic] = useState(true);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [importing, setImporting] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);
  const [started, setStarted] = useState(false);

  useEffect(() => {
    apiClient
      .get<BackfillCandidate[]>(`mail-connections/${connection.id}/backfill`)
      .then((found) => setCandidates(found ?? []))
      .catch((err: unknown) => setLoadError(errorMessage(err, "Couldn't look through your emails.")));
  }, [connection.id]);

  const chosen = automatic ? (candidates ?? []).map((c) => c.externalId) : [...picked];
  const allPicked = candidates !== null && picked.size === candidates.length;

  const toggle = (id: string) =>
    setPicked((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      return next;
    });

  const importEmails = async () => {
    setImporting(true);
    setImportError(null);
    try {
      await apiClient.post<{ jobId: string }>(`mail-connections/${connection.id}/backfill`, { externalIds: chosen });
      setStarted(true);
    } catch (err) {
      setImportError(errorMessage(err, "Couldn't import your emails."));
    } finally {
      setImporting(false);
    }
  };

  let body;
  if (loadError) {
    body = <ErrorNote>{loadError}</ErrorNote>;
  } else if (!candidates) {
    body = (
      <AppText variant="caption" muted>
        Looking for emails from the last {BACKFILL_DAYS} days…
      </AppText>
    );
  } else if (candidates.length === 0) {
    body = (
      <AppText variant="caption" muted>
        No emails in the last {BACKFILL_DAYS} days. New ones will still be picked up as they arrive.
      </AppText>
    );
  } else if (started) {
    body = (
      <AppText variant="caption" muted>
        Import started. Follow it in Settings → Jobs.
      </AppText>
    );
  } else {
    body = (
      <ScrollView contentContainerStyle={styles.sheetBody} keyboardShouldPersistTaps="handled">
        <SwitchRow
          title="Import automatically"
          detail={
            automatic
              ? `All ${plural(candidates.length)} from the last ${BACKFILL_DAYS} days will be imported.`
              : 'Choose which emails to import.'
          }
          value={automatic}
          onChange={setAutomatic}
        />
        {!automatic ? (
          <>
            <View style={styles.selectAll}>
              <PillButton
                label={allPicked ? 'Clear all' : 'Select all'}
                onPress={() => setPicked(allPicked ? new Set() : new Set(candidates.map((c) => c.externalId)))}
              />
            </View>
            {candidates.map((candidate) => {
              const on = picked.has(candidate.externalId);
              return (
                <Pressable
                  key={candidate.externalId}
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked: on }}
                  onPress={() => toggle(candidate.externalId)}
                  style={styles.email}
                >
                  {on ? <SquareCheck size={20} color={colors.primary} /> : <Square size={20} color={colors.faint} />}
                  <View style={styles.grow}>
                    <AppText numberOfLines={1}>{candidate.subject || '(no subject)'}</AppText>
                    <AppText variant="caption" muted numberOfLines={1}>
                      {senderName(candidate.sender)} ·{' '}
                      {new Date(candidate.receivedAt).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}
                    </AppText>
                  </View>
                </Pressable>
              );
            })}
          </>
        ) : null}
        {importError ? <ErrorNote>{importError}</ErrorNote> : null}
      </ScrollView>
    );
  }

  const canImport = candidates !== null && candidates.length > 0 && !started && !loadError;

  return (
    <Sheet
      visible
      title="Import past emails"
      subtitle={connection.account}
      onClose={onClose}
      size={canImport && !automatic ? 'tall' : 'auto'}
      footer={
        canImport ? (
          <Button disabled={importing || chosen.length === 0} onPress={() => void importEmails()}>
            {importing ? 'Importing…' : chosen.length === 0 ? 'Choose emails to import' : `Import ${plural(chosen.length)}`}
          </Button>
        ) : undefined
      }
    >
      {body}
    </Sheet>
  );
}

function MailRow({
  connection,
  lastImportAt,
  connecting,
  divider,
  onReconnect,
  onSyncNow,
  onImport,
  onSetPaused,
  onDisconnect
}: {
  connection: MailConnection;
  lastImportAt?: string | null;
  connecting: boolean;
  divider: boolean;
  onReconnect: () => void;
  onSyncNow: () => Promise<void>;
  onImport: () => void;
  onSetPaused: (paused: boolean) => Promise<void>;
  onDisconnect: () => Promise<void>;
}) {
  const [busy, setBusy] = useState(false);
  const paused = Boolean(connection.pausedAt);
  const canReconnect = connection.status !== 'active';
  const canPause = connection.status !== 'needs_reconnect';

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    try {
      await action();
    } finally {
      setBusy(false);
    }
  };

  const confirmDisconnect = () =>
    Alert.alert('Disconnect this mailbox?', `${connection.account} stops syncing to this budget. Imported transactions stay.`, [
      { text: 'Keep', style: 'cancel' },
      { text: 'Disconnect', style: 'destructive', onPress: () => void run(onDisconnect) }
    ]);

  return (
    <View style={[styles.row, divider && styles.divider]}>
      <View style={styles.rowTop}>
        <StatusIcon connection={connection} />
        <View style={styles.grow}>
          <AppText weight="medium" numberOfLines={1}>
            {connection.account}
          </AppText>
          <AppText variant="caption" muted>
            {statusText(connection, lastImportAt)}
          </AppText>
        </View>
      </View>
      <DocumentSharing connectionId={connection.id} />
      <View style={styles.actions}>
        {canReconnect ? <PillButton label="Reconnect" tone="primary" disabled={connecting} onPress={onReconnect} /> : null}
        {canPause && !paused ? (
          <PillButton
            label={connection.status === 'error' ? 'Try again' : 'Sync now'}
            disabled={busy}
            onPress={() => void run(onSyncNow)}
          />
        ) : null}
        {canPause ? <PillButton label="Import past emails" onPress={onImport} /> : null}
        {canPause ? (
          <PillButton label={paused ? 'Resume' : 'Pause'} disabled={busy} onPress={() => void run(() => onSetPaused(!paused))} />
        ) : null}
        <PillButton label="Disconnect" tone="danger" disabled={busy} onPress={confirmDisconnect} />
      </View>
    </View>
  );
}

/** Settings → Email sync: the Gmail accounts Pennywise reads bank alerts from. */
export function MailScreen() {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const { connections, loadError, connecting, ready, connect, setPaused, syncNow, disconnect, reload } = useMailConnections(budgetId);
  const sync = useSyncStatus();
  const [importing, setImporting] = useState<MailConnection | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  const refresh = async () => {
    setRefreshing(true);
    await reload();
    setRefreshing(false);
  };

  return (
    <Screen
      style={styles.screen}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="Email sync" subtitle="Gmail accounts Pennywise reads bank alerts from" />

      {loadError ? <ErrorNote>{loadError}</ErrorNote> : null}
      {!connections && !loadError ? (
        <Card>
          <AppText variant="caption" muted>
            Loading…
          </AppText>
        </Card>
      ) : null}

      {connections?.length === 0 ? (
        <EmptyState
          icon={<Mail size={24} color={colors.primary} />}
          title="Turn bank emails into transactions"
          body="Only your Gmail connections appear here. Connect your own inbox to import bank alerts into this budget. Members can see imported transactions. Original emails and statements stay private unless you share them."
        />
      ) : null}

      {connections && connections.length > 0 ? (
        <Card style={styles.listCard}>
          {connections.map((connection, index) => (
            <MailRow
              key={connection.id}
              connection={connection}
              lastImportAt={sync?.mailboxes.find((m) => m.id === connection.id)?.lastImportAt}
              connecting={connecting}
              divider={index > 0}
              onReconnect={connect}
              onSyncNow={() => syncNow(connection)}
              onImport={() => setImporting(connection)}
              onSetPaused={(paused) => setPaused(connection, paused)}
              onDisconnect={() => disconnect(connection)}
            />
          ))}
        </Card>
      ) : null}

      {connections ? (
        <Button disabled={connecting || !ready} onPress={connect}>
          {connecting ? 'Connecting…' : connections.length > 0 ? 'Connect another Gmail' : 'Connect Gmail'}
        </Button>
      ) : null}
      {!ready ? (
        <AppText variant="caption" tone="faint">
          Google sign-in isn't set up in this build of the app.
        </AppText>
      ) : null}

      {importing ? <BackfillSheet connection={importing} onClose={() => setImporting(null)} /> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.lg
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  listCard: {
    paddingVertical: spacing.xs
  },
  row: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  rowTop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  actions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
    paddingLeft: 20 + spacing.md
  },
  sheetBody: {
    gap: spacing.md,
    paddingBottom: spacing.md
  },
  selectAll: {
    flexDirection: 'row'
  },
  email: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.sm
  }
});
