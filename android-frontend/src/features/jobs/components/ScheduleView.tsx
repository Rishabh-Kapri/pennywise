import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { RefreshControl, StyleSheet, View } from 'react-native';
import { CalendarClock, MailCheck } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { IconTile } from '../../../components/IconTile';
import { Appear } from '../../../components/Motion';
import { Screen } from '../../../components/Screen';
import { SkeletonList } from '../../../components/Skeleton';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import { ApiError, apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';
import { formatAgo, formatTime } from '../jobText';
import { JobCleanupCard } from './JobCleanupCard';
import type { JobSchedule, JobScheduleList, JobScheduleRun, JobStatus } from '../types';

// Port of react-frontend jobs/components/ScheduleView.tsx.

const MAILBOX_RENEWAL = 'mailbox.watch.start';

const TITLES: Record<string, string> = {
  [MAILBOX_RENEWAL]: 'Keep email sync active'
};

const RUN_LABELS: Record<JobStatus, string> = {
  queued: 'queued',
  running: 'running',
  succeeded: 'succeeded',
  dead: 'failed',
  cancelled: 'cancelled'
};

/** Plain words for a daily schedule; anything else shows its cron expression. */
function describeTiming(schedule: JobSchedule): string {
  const [minute, hour, ...rest] = schedule.cron.trim().split(/\s+/);
  const daily = rest.length === 3 && rest.every((field) => field === '*');
  if (daily && /^\d{1,2}$/.test(minute) && /^\d{1,2}$/.test(hour)) {
    return `Every day at ${hour.padStart(2, '0')}:${minute.padStart(2, '0')} ${schedule.timezone}`;
  }
  return `Cron ${schedule.cron} (${schedule.timezone})`;
}

function LastRun({ run }: { run?: JobScheduleRun }) {
  if (!run) {
    return (
      <AppText variant="caption" tone="faint">
        Hasn't run yet
      </AppText>
    );
  }
  const failed = run.status === 'dead';
  return (
    <>
      <AppText variant="caption" tone={failed ? 'danger' : 'faint'}>
        Last run: {RUN_LABELS[run.status]} {formatAgo(run.completedAt ?? run.scheduledFor)}
      </AppText>
      {failed && run.lastError ? (
        <AppText variant="caption" tone="danger" numberOfLines={3}>
          {run.lastError}
        </AppText>
      ) : null}
    </>
  );
}

/** The budget's recurring jobs, such as each mailbox's daily Gmail renewal. */
export function ScheduleView({ tabs }: { tabs: ReactNode }) {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [list, setList] = useState<JobScheduleList | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async () => {
    try {
      setList(await apiClient.get<JobScheduleList>('jobs/schedules'));
      setError(null);
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 404
          ? "This server doesn't support schedules yet."
          : errorMessage(err, "Couldn't load the schedules.")
      );
    }
  }, []);

  useEffect(() => {
    if (budgetId) void load();
  }, [budgetId, load]);

  const refresh = async () => {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  };

  let body: ReactNode;
  if (error) {
    body = <EmptyState icon={<CalendarClock color={colors.primary} size={24} />} title="No schedules" body={error} />;
  } else if (!list) {
    body = <SkeletonList label="Loading schedules" rows={3} together />;
  } else if (!list.enabled) {
    body = (
      <EmptyState
        icon={<CalendarClock color={colors.primary} size={24} />}
        title="The job queue is off"
        body="Set JOB_DRIVER=postgres on the API to see schedules here."
      />
    );
  } else if (list.schedules.length === 0 && !list.cleanup) {
    body = <EmptyState icon={<CalendarClock color={colors.primary} size={24} />} title="Nothing runs on a schedule yet" />;
  } else {
    body = (
      <>
        {list.schedules.some((schedule) => schedule.type === MAILBOX_RENEWAL) ? (
          <Caption style={styles.intro}>
            Each mailbox renews its link with Gmail once a day so new emails keep arriving. Pause a mailbox in Settings →
            Email sync to turn its renewal off.
          </Caption>
        ) : null}
        {list.schedules.length > 0 ? (
          <Card style={layout.padYXs}>
            {list.schedules.map((schedule, index) => (
              <Appear key={schedule.id} index={index}>
                <View style={[styles.row, index > 0 && layout.dividerTop]}>
                  <IconTile size={36} tone={schedule.enabled ? 'primary' : 'neutral'}>
                    {schedule.type === MAILBOX_RENEWAL ? (
                      <MailCheck size={17} color={schedule.enabled ? colors.primary : colors.faint} />
                    ) : (
                      <CalendarClock size={17} color={schedule.enabled ? colors.primary : colors.faint} />
                    )}
                  </IconTile>
                  <View style={layout.growTight}>
                    <View style={layout.rowSm}>
                      <AppText weight="medium" numberOfLines={1} style={layout.grow}>
                        {TITLES[schedule.type] ?? schedule.type}
                      </AppText>
                      <View style={[styles.dot, schedule.enabled && styles.dotOn]} />
                      <AppText variant="caption" tone={schedule.enabled ? 'success' : 'faint'}>
                        {schedule.enabled ? 'On' : 'Off'}
                      </AppText>
                    </View>
                    {schedule.label ? <Caption numberOfLines={1}>{schedule.label}</Caption> : null}
                    <Caption>
                      {describeTiming(schedule)}
                      {schedule.enabled ? ` · Next ${formatTime(schedule.nextRunAt)}` : ''}
                    </Caption>
                    <LastRun run={schedule.lastRun} />
                  </View>
                </View>
              </Appear>
            ))}
          </Card>
        ) : null}
        {list.cleanup ? (
          <JobCleanupCard
            cleanup={list.cleanup}
            onSaved={(cleanup) => setList({ ...list, cleanup })}
            lastRun={<LastRun run={list.cleanup.lastRun} />}
          />
        ) : null}
      </>
    );
  }

  return (
    <Screen
      style={layout.gapLg}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="Jobs" />
      {tabs}
      {body}
    </Screen>
  );
}

const styles = StyleSheet.create({
  intro: {
    marginHorizontal: spacing.xs
  },
  row: {
    flexDirection: 'row',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  dot: { width: 7, height: 7, borderRadius: 4, backgroundColor: colors.faint },
  dotOn: { backgroundColor: colors.success }
});
