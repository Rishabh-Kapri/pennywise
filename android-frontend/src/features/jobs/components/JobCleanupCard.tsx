import { useState, type ReactNode } from 'react';
import { View } from 'react-native';
import { Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { ChoiceChips, ErrorNote, SwitchRow } from '../../../components/Form';
import { layout } from '../../../components/layout';
import { apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';
import { CLEANUP_INTRO, CLEANUP_WARNING, EVERY_CHOICES, KEEP_CHOICES } from '../jobCleanup';
import { formatTime } from '../jobText';
import type { JobCleanup, JobCleanupSettings } from '../types';

/** Whether, when and how far back old jobs are cleared. Each choice saves at once. */
export function JobCleanupCard({
  cleanup,
  onSaved,
  lastRun
}: {
  cleanup: JobCleanup;
  onSaved: (cleanup: JobCleanup) => void;
  lastRun: ReactNode;
}) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const locked = saving || !cleanup.canEdit;

  const save = async (change: Partial<JobCleanupSettings>) => {
    if (locked) return;
    const { enabled, keepDays, every } = cleanup;
    setSaving(true);
    setError(null);
    try {
      onSaved(await apiClient.put<JobCleanup>('jobs/cleanup', { enabled, keepDays, every, ...change }));
    } catch (err) {
      setError(errorMessage(err, "Couldn't save this."));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card style={layout.gapMd}>
      <SwitchRow
        title="Clear old jobs"
        detail={CLEANUP_INTRO}
        value={cleanup.enabled}
        disabled={locked}
        onChange={(enabled) => void save({ enabled })}
      />
      <Caption>{CLEANUP_WARNING}</Caption>
      {cleanup.enabled ? (
        <>
          <View style={layout.gapSm}>
            <Caption>Keep jobs for</Caption>
            <ChoiceChips
              options={KEEP_CHOICES}
              value={String(cleanup.keepDays) as (typeof KEEP_CHOICES)[number]['value']}
              onChange={(days) => void save({ keepDays: Number(days) })}
            />
          </View>
          <View style={layout.gapSm}>
            <Caption>Check</Caption>
            <ChoiceChips options={EVERY_CHOICES} value={cleanup.every} onChange={(every) => void save({ every })} />
          </View>
          {cleanup.nextRunAt ? <Caption>Next {formatTime(cleanup.nextRunAt)}</Caption> : null}
        </>
      ) : null}
      {cleanup.enabled || cleanup.lastRun ? lastRun : null}
      {cleanup.canEdit ? null : <Caption>Only the budget's owner can change this.</Caption>}
      {error ? <ErrorNote>{error}</ErrorNote> : null}
    </Card>
  );
}
