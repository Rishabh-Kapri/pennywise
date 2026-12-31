import { useCallback, useEffect, useMemo, useState } from 'react';
import { Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { ArrowUpRight, RefreshCw, RotateCcw } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Caret, Fold } from '../../../components/Motion';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { useCanEdit } from '../../sharing/useCanEdit';
import { formatDuration, rowReason, rowTitle } from '../jobText';
import { buildAttempts, canRunAgain, carrierJob, focusJob, isReceiptRow, isStatementRow, jobLabel, jobState, rowJobs, rowReceipt, shortSteps, waitingForServer, type JobRow } from '../jobTree';
import { MessageSent } from './MessageSent';
import { MessageTrail } from './MessageTrail';
import { StepTrack } from './StepTrack';
import type { JobDetail, MessageStepResult } from '../types';
import { errorText } from '../../../utils/errors';

function JsonSection({ title, value }: { title: string; value: unknown }) {
  const [open, setOpen] = useState(false);
  if (value === undefined || value === null) return null;
  return (
    <View style={layout.gapXs}>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpen(!open)}>
        <AppText variant="caption" tone="primary" weight="medium">{open ? 'Hide' : 'Show'} {title.toLowerCase()}</AppText>
      </Pressable>
      {open ? (
        <View style={styles.json}>
          <AppText variant="caption" selectable style={styles.mono}>{JSON.stringify(value, null, 2)}</AppText>
        </View>
      ) : null}
    </View>
  );
}

/** One message, statement or bill: how it was handled and what can be done about it. */
export function JobDetailSheet({
  row,
  onClose,
  onChanged,
  onOpenTransaction
}: {
  row: JobRow;
  onClose: () => void;
  onChanged: () => void;
  onOpenTransaction: (id: string) => void;
}) {
  const canEdit = useCanEdit();
  const jobs = rowJobs(row);
  const focus = focusJob(row);
  const [pickedId, setPickedId] = useState(focus.id);
  const [details, setDetails] = useState<Record<string, JobDetail>>({});
  const [technical, setTechnical] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);

  const load = useCallback(async (id: string) => {
    try {
      const detail = await apiClient.get<JobDetail>(`jobs/${id}`);
      setDetails((current) => ({ ...current, [id]: detail }));
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load(focus.id);
  }, [focus.id, load]);

  // The message and what was read from it are in another job than how it ended.
  const carrierId = carrierJob(row)?.id;
  useEffect(() => {
    if (carrierId && carrierId !== focus.id) void load(carrierId);
  }, [carrierId, focus.id, load]);

  useEffect(() => {
    void load(pickedId);
  }, [pickedId, load]);

  const shown = details[pickedId];
  const attempts = useMemo(() => (shown ? buildAttempts(shown.events) : []), [shown]);
  const stepResult = shown?.result as MessageStepResult | null | undefined;
  const models = jobs.filter((job) => job.usage && job.usage.calls > 0);
  const dead = jobs.find((job) => job.status === 'dead');
  const reason = (details[focus.id]?.payload as { reason?: string } | undefined)?.reason;
  const isMessage = row.jobs[0].type === 'message.received';
  const receipt = rowReceipt(row);
  const created = receipt?.transactionId ? [receipt.transactionId] : jobs.flatMap((job) => (job.type === 'transaction.create' ? (job.transactionIds ?? []) : []));
  const what = (
    <View style={layout.gapXs}>
      <AppText>{rowReason(row, reason)}</AppText>
      {['failed', 'retrying'].includes(jobState(focus)) && !waitingForServer(focus) && focus.lastError ? (
        <AppText variant="caption" tone="danger" selectable>{focus.lastError}</AppText>
      ) : null}
    </View>
  );

  const act = async (id: string, action: 'retry' | 'cancel' | 'run-again') => {
    setBusy(true);
    try {
      await apiClient.post(`jobs/${id}/${action}`, {});
      onChanged();
      onClose();
    } catch (err) {
      Alert.alert(action === 'run-again' ? "Couldn't run it again" : `Couldn't ${action} the job`, errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      visible
      size="tall"
      title={rowTitle(row)}
      onClose={onClose}
      footer={
        !canEdit ? undefined : dead ? (
          <Button icon={RotateCcw} busy={busy} onPress={() => void act(dead.id, 'retry')}>Retry</Button>
        ) : canRunAgain(row) ? (
          <Button variant="secondary" icon={RefreshCw} busy={busy} onPress={() => void act(row.jobs[0].id, 'run-again')}>Run again</Button>
        ) : undefined
      }
    >
      <ScrollView contentContainerStyle={layout.gapLg} showsVerticalScrollIndicator={false}>
        {isMessage ? (
          <MessageTrail row={row} reason={what} detail={carrierId ? details[carrierId] : undefined} failed={failed} />
        ) : (
          <>
            {isStatementRow(row) || (isReceiptRow(row) && receipt?.status !== 'attached') ? <StepTrack steps={shortSteps(row)} /> : null}
            {what}
          </>
        )}
        {created.map((id, index) => (
          <Button
            key={id}
            size="sm"
            variant="secondary"
            icon={ArrowUpRight}
            onPress={() => {
              onClose();
              onOpenTransaction(id);
            }}
          >
            {created.length > 1 ? `Open transaction ${index + 1}` : 'Open transaction'}
          </Button>
        ))}

        {models.length > 0 ? (
          <View style={layout.gapXs}>
            {models.map((job) => (
              <Caption key={job.id}>
                {jobLabel(job.type)}: {job.usage?.model ?? 'AI'} · {job.usage?.cloud ? 'cloud' : 'your server'}
                {job.usage?.failed ? ` · ${job.usage.failed} of ${job.usage.calls} calls failed` : ''}
              </Caption>
            ))}
          </View>
        ) : null}

        <Pressable
          accessibilityRole="button"
          accessibilityState={{ expanded: technical }}
          style={({ pressed }) => [layout.rowSm, pressed && layout.pressed]}
          onPress={() => setTechnical(!technical)}
        >
          <Caret open={technical} size={14} />
          <Caption weight="medium">Technical details</Caption>
        </Pressable>

        <Fold open={technical}>
          <View style={layout.gapMd}>
            {jobs.length > 1 ? (
              <View style={styles.picker}>
                {jobs.map((job) => (
                  <Pressable
                    key={job.id}
                    accessibilityRole="button"
                    accessibilityState={{ selected: job.id === pickedId }}
                    style={[styles.pick, job.id === pickedId && layout.tintPrimary]}
                    onPress={() => setPickedId(job.id)}
                  >
                    <AppText variant="caption" weight="medium" tone={job.id === pickedId ? 'primary' : 'muted'}>{jobLabel(job.type)}</AppText>
                  </Pressable>
                ))}
              </View>
            ) : null}
            {shown ? (
              <>
                {shown.private ? <AppText variant="caption" muted>It's about something private, so its details aren't shown.</AppText> : null}
                {attempts.map((attempt, index) => (
                  <View key={attempt.startedAt} style={layout.gapXs}>
                    <AppText variant="caption">
                      Attempt {index + 1}
                      {attempt.durationMs !== null ? ` · ${formatDuration(attempt.durationMs)}` : ''}
                      {attempt.end && attempt.end.type !== 'completed' ? ' · Failed' : ''}
                    </AppText>
                    {attempt.end?.error ? <AppText variant="caption" tone="danger" selectable>{attempt.end.error}</AppText> : null}
                  </View>
                ))}
                <MessageSent detail={shown} />
                <JsonSection title="Input" value={shown.payload} />
                <JsonSection title="Output" value={stepResult?.output ?? shown.result} />
                {stepResult?.nextJobType ? (
                  <Caption>Next step: {jobLabel(stepResult.nextJobType)}</Caption>
                ) : null}
                <AppText variant="caption" tone="faint" selectable>{shown.type} on {shown.queue} · {shown.id}</AppText>
                {canEdit && shown.status === 'queued' ? (
                  <Button size="sm" variant="secondary" disabled={busy} onPress={() => void act(shown.id, 'cancel')}>Cancel job</Button>
                ) : null}
              </>
            ) : (
              <Caption>Loading…</Caption>
            )}
          </View>
        </Fold>
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  picker: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.xs },
  pick: { paddingHorizontal: spacing.md, paddingVertical: spacing.xs, borderRadius: radii.full, backgroundColor: colors.surfaceStrong },
  json: { padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong },
  mono: { fontFamily: 'monospace' }
});
