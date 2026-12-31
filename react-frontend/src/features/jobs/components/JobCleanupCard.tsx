import { useState, type ReactNode } from 'react';
import { Field, Options, Segmented, Select } from '@/components/common';
import { errorMessage } from '@/utils';
import { CLEANUP_INTRO, CLEANUP_WARNING, EVERY_CHOICES, KEEP_CHOICES } from '../jobCleanup';
import { formatTime } from '../jobTime';
import { saveJobCleanup } from '../scheduleApi';
import type { JobCleanup, JobCleanupSettings } from '../types/schedule.types';
import styles from './Schedules.module.css';

const ON_OFF = [
  { value: 'off', label: 'Off' },
  { value: 'on', label: 'On' },
] as const;

/** Whether, when and how far back old jobs are cleared. Each choice saves at once. */
export function JobCleanupCard({
  initial,
  lastRun,
}: {
  initial: JobCleanup;
  lastRun: (cleanup: JobCleanup) => ReactNode;
}) {
  const [cleanup, setCleanup] = useState(initial);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const locked = saving || !cleanup.canEdit;

  const save = async (change: Partial<JobCleanupSettings>) => {
    const { enabled, keepDays, every } = cleanup;
    setSaving(true);
    setError(null);
    try {
      setCleanup(await saveJobCleanup({ enabled, keepDays, every, ...change }));
    } catch (err) {
      setError(errorMessage(err, "Couldn't save this."));
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className={styles.cleanup} aria-label="Clear old jobs">
      <div className={styles.cleanupHead}>
        <h3 className={styles.title}>Clear old jobs</h3>
        <Segmented
          label="Clear old jobs"
          options={ON_OFF.map((option) => ({ ...option, disabled: locked }))}
          value={cleanup.enabled ? 'on' : 'off'}
          onChange={(value) => void save({ enabled: value === 'on' })}
        />
      </div>
      <p className={styles.timing}>{CLEANUP_INTRO}</p>
      <p className={styles.timing}>{CLEANUP_WARNING}</p>
      {cleanup.enabled && (
        <>
          <div className={styles.cleanupChoices}>
            <Field label="Keep jobs for">
              {(id) => (
                <Select
                  id={id}
                  value={String(cleanup.keepDays)}
                  disabled={locked}
                  onChange={(event) => void save({ keepDays: Number(event.target.value) })}
                >
                  <Options items={KEEP_CHOICES} />
                </Select>
              )}
            </Field>
            <Field label="Check">
              {(id) => (
                <Select
                  id={id}
                  value={cleanup.every}
                  disabled={locked}
                  onChange={(event) => void save({ every: event.target.value as JobCleanupSettings['every'] })}
                >
                  <Options items={EVERY_CHOICES} />
                </Select>
              )}
            </Field>
          </div>
          {cleanup.nextRunAt && <div className={styles.timing}>Next {formatTime(cleanup.nextRunAt)}</div>}
        </>
      )}
      {(cleanup.enabled || cleanup.lastRun) && lastRun(cleanup)}
      {!cleanup.canEdit && <p className={styles.timing}>Only the budget's owner can change this.</p>}
      {error && (
        <p className={styles.failed} role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
