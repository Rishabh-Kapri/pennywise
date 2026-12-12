import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { RefreshControl, StyleSheet, View } from 'react-native';
import { CalendarClock } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import { ApiError, apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';
import { formatAgo, formatTime } from '../jobText';
import type { JobSchedule, JobScheduleList, JobScheduleRun, JobStatus } from '../types';

// Port of react-frontend jobs/components/ScheduleView.tsx. Read only.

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
    body = <EmptyState icon={<CalendarClock color={colors.faint} size={24} />} title="No schedules" body={error} />;
  } else if (!list) {
    body = (
      <Card>
        <AppText variant="caption" muted>
          Loading schedules…
        </AppText>
      </Card>
    );
  } else if (!list.enabled) {
    body = (
      <EmptyState
        icon={<CalendarClock color={colors.faint} size={24} />}
        title="The job queue is off"
        body="Set JOB_DRIVER=postgres on the API to see schedules here."
      />
    );
  } else if (list.schedules.length === 0) {
    body = <EmptyState icon={<CalendarClock color={colors.faint} size={24} />} title="Nothing runs on a schedule yet" />;
  } else {
    body = (
      <>
        {list.schedules.some((schedule) => schedule.type === MAILBOX_RENEWAL) ? (
          <AppText variant="caption" muted style={styles.intro}>
            Each mailbox renews its link with Gmail once a day so new emails keep arriving. Pause a mailbox in Settings →
            Email sync to turn its renewal off.
          </AppText>
        ) : null}
        <Card style={styles.listCard}>
          {list.schedules.map((schedule, index) => (
            <View key={schedule.id} style={[styles.row, index > 0 && styles.divider]}>
              <View style={styles.head}>
                <AppText weight="medium" numberOfLines={1} style={styles.title}>
                  {TITLES[schedule.type] ?? schedule.type}
                  {schedule.label ? <AppText muted> · {schedule.label}</AppText> : null}
                </AppText>
                <AppText variant="caption" weight="semibold" tone={schedule.enabled ? 'success' : 'faint'}>
                  {schedule.enabled ? 'On' : 'Off'}
                </AppText>
              </View>
              <AppText variant="caption" muted>
                {describeTiming(schedule)}
                {schedule.enabled ? ` · Next ${formatTime(schedule.nextRunAt)}` : ''}
              </AppText>
              <LastRun run={schedule.lastRun} />
            </View>
          ))}
        </Card>
      </>
    );
  }

  return (
    <Screen
      style={styles.screen}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="Jobs" />
      {tabs}
      {body}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.lg
  },
  intro: {
    marginHorizontal: spacing.xs
  },
  listCard: {
    paddingVertical: spacing.xs
  },
  row: {
    gap: 2,
    paddingVertical: spacing.md
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  title: {
    flex: 1
  }
});
